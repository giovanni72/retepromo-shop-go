package main

import (
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"app/internal/diskatomic"
	"app/internal/releasefeed"
)

func distributionCommand(action string, args []string, flags *flag.FlagSet, keyPath *string) error {
	channel := flags.String("channel", releasefeed.Stable, "Canale stable o preview")
	if action == "verify-feed" {
		file := flags.String("feed", "", "Distribuzione firmata")
		if err := flags.Parse(args); err != nil {
			return help(err)
		}
		if flags.NArg() != 0 || !releasefeed.ValidChannel(*channel) || *file == "" || *keyPath == "" {
			return errors.New(usage)
		}
		key, err := releasefeed.ReadPublicKey(*keyPath)
		if err != nil {
			return err
		}
		verified, err := loadFeed(*file, *channel, key)
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(verified)
	}
	sequence := flags.Int64("sequence", 0, "Sequenza crescente del canale")
	output := flags.String("output", "", "Nuovo file JSON")
	var bundles []string
	flags.Func("bundle", "Pacchetto già firmato, ripetibile per piattaforma", func(path string) error {
		bundles = append(bundles, path)
		return nil
	})
	if err := flags.Parse(args); err != nil {
		return help(err)
	}
	if flags.NArg() != 0 || !releasefeed.ValidChannel(*channel) || *sequence < 1 || *output == "" || *keyPath == "" || len(bundles) < 1 || len(bundles) > 4 {
		return errors.New(usage)
	}
	key, err := releasefeed.ReadPrivateKey(*keyPath)
	if err != nil {
		return err
	}
	distribution, err := assembleFeed(*channel, *sequence, bundles, key)
	if err != nil {
		return err
	}
	return writeFeed(*output, distribution)
}

func assembleFeed(channel string, sequence int64, bundles []string, key ed25519.PrivateKey) ([]byte, error) {
	distribution := releasefeed.Distribution{Format: 1, Product: releasefeed.Product, Channel: channel, Sequence: sequence}
	for i, bundle := range bundles {
		info, artifact, err := inspectArchive(bundle, key.Public().(ed25519.PublicKey), "")
		if err != nil {
			return nil, err
		}
		if i == 0 {
			distribution.Version, distribution.Revision, distribution.Dirty = info.Version, info.Build.Revision, info.Build.Dirty
		}
		if info.Version != distribution.Version || info.Build.Revision != distribution.Revision || info.Build.Dirty != distribution.Dirty {
			return nil, errors.New("I pacchetti devono condividere versione e revisione del sorgente.")
		}
		distribution.Artifacts = append(distribution.Artifacts, artifact)
	}
	slices.SortFunc(distribution.Artifacts, func(a, b releasefeed.Artifact) int { return strings.Compare(a.Platform, b.Platform) })
	return releasefeed.Sign(distribution, key)
}

func loadFeed(path, channel string, key ed25519.PublicKey) (releasefeed.Verified, error) {
	file, err := regularFile(path)
	if err != nil {
		return releasefeed.Verified{}, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, releasefeed.MaxDocument+1))
	if err != nil {
		return releasefeed.Verified{}, err
	}
	return releasefeed.Verify(data, channel, key)
}

func writeFeed(output string, data []byte) error {
	parent := filepath.Dir(output)
	file, err := os.CreateTemp(parent, ".distribution-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = file.Write(append(data, '\n'))
	if err == nil {
		err = file.Sync()
	}
	if err := errors.Join(err, file.Close()); err != nil {
		return err
	}
	if err := diskatomic.RenameNew(file.Name(), output); err != nil {
		return err
	}
	if err := diskatomic.SyncDir(parent); err != nil {
		return fmt.Errorf("distribuzione pubblicata, sincronizzazione fallita: %w", err)
	}
	return nil
}
