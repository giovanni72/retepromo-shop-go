package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"os"
	"path/filepath"
	"time"

	"app/internal/diskatomic"

	"app/internal/deploymentdb"
)

func backup(ctx context.Context, settings settings, output string) error {
	if !absent(output) {
		return errors.New("La destinazione del backup deve essere nuova.")
	}
	conn, err := openOffline(ctx, settings.db)
	if err != nil {
		return err
	}
	defer closeConnection(conn)
	major, err := serverMajor(ctx, conn)
	if err != nil {
		return err
	}
	migrations, digest, err := migrationLedger(ctx, conn)
	if err != nil {
		return err
	}
	keys, err := originalKeys(ctx, conn)
	if err != nil {
		return err
	}

	parent := filepath.Dir(output)
	stage, err := os.MkdirTemp(parent, ".shop-backup-")
	if err != nil {
		return errors.New("Impossibile preparare la directory privata del backup.")
	}
	defer os.RemoveAll(stage)
	if err := captureFiles(ctx, settings, stage, len(keys) == 0); err != nil {
		return err
	}
	if err := newFile(filepath.Join(stage, databaseFile), func(file *os.File) error {
		return deploymentdb.PostgresCommand(ctx, settings.db, nil, file, "pg_dump", "--format=custom", "--quote-all-identifiers", "--no-password")
	}); err != nil {
		return errors.New("pg_dump non ha completato il backup. Verifica gli strumenti PostgreSQL e i permessi di lettura.")
	}
	if err := checkDump(ctx, stage); err != nil {
		return err
	}
	entries, err := index(ctx, stage)
	if err != nil {
		return errors.New("Impossibile calcolare i checksum del backup.")
	}
	if !hasOriginals(entries, keys) {
		return errors.New("Mancano originali registrati nel database. Controlla il percorso dell’archivio immagini.")
	}
	if err := deploymentdb.CheckOffline(ctx, conn); err != nil {
		return err
	}
	manifest := manifest{Format: 1, Created: time.Now().UTC(), Postgres: major, Migrations: migrations, MigrationSHA: digest, Entries: entries}
	if err := newFile(filepath.Join(stage, manifestFile), func(file *os.File) error {
		encoder := json.NewEncoder(file)
		encoder.SetIndent("", "  ")
		return encoder.Encode(manifest)
	}); err != nil {
		return errors.New("Impossibile salvare il manifest del backup.")
	}
	if _, err := verifyArchive(ctx, stage); err != nil {
		return err
	}
	if err := diskatomic.SyncTreeDirectories(stage); err != nil || ctx.Err() != nil {
		return errors.New("Impossibile sincronizzare i file del backup prima della pubblicazione.")
	}
	if err := diskatomic.RenameNew(stage, output); err != nil {
		return errors.New("Impossibile pubblicare il backup nella nuova destinazione.")
	}
	if err := diskatomic.SyncDir(parent); err != nil {
		return errors.New("Backup pubblicato. Sincronizzazione della destinazione non riuscita: verifica il backup prima di usarlo.")
	}
	return nil
}

func captureFiles(ctx context.Context, settings settings, stage string, emptyMedia bool) error {
	envDir, err := openDirectory(filepath.Dir(settings.envPath))
	if err != nil {
		return errors.New("Impossibile aprire la directory della configurazione.")
	}
	defer envDir.Close()
	configCopy := filepath.Join(stage, configurationFile)
	if err := copyFile(ctx, envDir, filepath.Base(settings.envPath), configCopy); err != nil {
		return errors.New("Impossibile copiare la configurazione privata.")
	}
	values, err := readEnvironment(configCopy)
	if err != nil || !maps.Equal(settings.values, values) {
		return errors.New("La configurazione è cambiata durante la copia.")
	}
	media := filepath.Join(stage, mediaDirectory)
	if emptyMedia && absent(settings.media) {
		if err := os.Mkdir(media, 0o700); err != nil {
			return errors.New("Impossibile preparare la copia dell’archivio immagini vuoto.")
		}
		return nil
	}
	if err := copyTree(ctx, settings.media, media); err != nil {
		return errors.New("Impossibile copiare l’archivio immagini. Verifica percorso, permessi, spazio e file regolari.")
	}
	return nil
}

func restore(ctx context.Context, settings settings, archive string) error {
	if !absent(settings.media) {
		return errors.New("Il ripristino richiede un percorso immagini nuovo.")
	}
	recorded, err := verifyArchive(ctx, archive)
	if err != nil {
		return err
	}
	parent := filepath.Dir(settings.media)
	stage, err := os.MkdirTemp(parent, ".shop-restore-")
	if err != nil {
		return errors.New("Impossibile preparare l’area privata di ripristino.")
	}
	defer os.RemoveAll(stage)
	stagedMedia, err := stageRestore(ctx, archive, stage, recorded)
	if err != nil {
		return err
	}
	source, err := readEnvironment(filepath.Join(stage, configurationFile))
	if err != nil {
		return err
	}
	if err := checkKeys(source, settings.values); err != nil {
		return err
	}
	conn, err := openOffline(ctx, settings.db)
	if err != nil {
		return err
	}
	defer closeConnection(conn)
	if err := deploymentdb.CheckEmpty(ctx, conn); err != nil {
		return err
	}
	major, err := serverMajor(ctx, conn)
	if err != nil {
		return err
	}
	if major < recorded.Postgres {
		return errors.New("La destinazione usa una versione PostgreSQL precedente a quella del backup.")
	}
	dump, err := os.Open(filepath.Join(stage, databaseFile))
	if err != nil {
		return errors.New("Impossibile aprire la copia verificata del dump.")
	}
	defer dump.Close()
	if err := publishMedia(ctx, stagedMedia, settings.media); err != nil {
		return err
	}
	if err := deploymentdb.PostgresCommand(ctx, settings.db, dump, nil, "pg_restore", "--single-transaction", "--exit-on-error",
		"--no-owner", "--no-privileges", "--no-password", "--dbname", settings.db.Path[1:]); err != nil {
		return errors.New("Ripristino PostgreSQL fallito o esito incerto. Le immagini sono conservate. Verifica entrambe le destinazioni prima di riprovare.")
	}
	count, digest, err := migrationLedger(ctx, conn)
	if err != nil || count != recorded.Migrations || digest != recorded.MigrationSHA {
		return errors.New("Ripristino eseguito, ma il registro delle migrazioni non corrisponde al backup. Mantieni fermi i servizi.")
	}
	keys, err := originalKeys(ctx, conn)
	if err != nil || !hasOriginals(recorded.Entries, keys) {
		return errors.New("Ripristino eseguito, ma i riferimenti agli originali non corrispondono al backup. Mantieni fermi i servizi.")
	}
	return nil
}

func stageRestore(ctx context.Context, archive, stage string, recorded manifest) (string, error) {
	root, err := openDirectory(archive)
	if err != nil {
		return "", errors.New("Impossibile leggere il backup.")
	}
	defer root.Close()
	for _, name := range []string{databaseFile, configurationFile} {
		if err := copyFile(ctx, root, name, filepath.Join(stage, name)); err != nil {
			return "", errors.New("Impossibile copiare database e configurazione del backup.")
		}
	}
	media := filepath.Join(stage, mediaDirectory)
	if err := copyTree(ctx, filepath.Join(archive, mediaDirectory), media); err != nil {
		return "", errors.New("Impossibile preparare le immagini da ripristinare.")
	}
	entries, err := index(ctx, stage)
	if err != nil || !maps.Equal(entries, recorded.Entries) {
		return "", errors.New("Le copie di ripristino non corrispondono al manifest.")
	}
	if err := checkDump(ctx, stage); err != nil {
		return "", err
	}
	if err := diskatomic.SyncTreeDirectories(media); err != nil {
		return "", errors.New("Impossibile sincronizzare le immagini prima del ripristino.")
	}
	return media, nil
}

func checkDump(ctx context.Context, dir string) error {
	file, err := os.Open(filepath.Join(dir, databaseFile))
	if err != nil {
		return errors.New("Impossibile aprire il dump PostgreSQL.")
	}
	defer file.Close()
	if !dumpHeader(file) {
		return errors.New("Il dump PostgreSQL non è nel formato previsto.")
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return errors.New("Impossibile leggere il dump PostgreSQL.")
	}
	if err := deploymentdb.PostgresCommand(ctx, nil, file, nil, "pg_restore", "--list"); err != nil {
		return errors.New("pg_restore non riesce a leggere l’indice del dump PostgreSQL.")
	}
	return nil
}

func publishMedia(ctx context.Context, stage, target string) error {
	if ctx.Err() != nil || diskatomic.RenameNew(stage, target) != nil {
		return errors.New("Impossibile installare le immagini nel nuovo percorso.")
	}
	parent := filepath.Dir(target)
	if err := diskatomic.SyncDir(parent); err != nil {
		if diskatomic.RenameNew(target, stage) != nil || diskatomic.SyncDir(parent) != nil {
			return errors.New("Ripristino PostgreSQL non avviato. Verifica il percorso immagini dopo l’errore di sincronizzazione.")
		}
		return errors.New("Ripristino PostgreSQL non avviato. Impossibile sincronizzare il percorso immagini.")
	}
	return nil
}
