package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"time"

	"app/internal/releaseagent"
	"app/internal/releasecontrol"
	"app/internal/releasefeed"
)

type updateSupervisor struct {
	root, env, keyPath, channel string
	feed                        *url.URL
	units                       managedServices
	timeout                     time.Duration
	mutex                       sync.Mutex
	moduleUpload                sync.Mutex
	job                         *releaseagent.Job
	moduleJob                   *moduleJournal
	wake                        chan struct{}
}

func superviseCommand(args []string, flags *flag.FlagSet, key *string) error {
	var supervisor updateSupervisor
	var feedURL, probeURL string
	flags.StringVar(&supervisor.root, "root", "", "Directory di controllo delle release")
	flags.StringVar(&supervisor.env, "env", "", "Configurazione privata del servizio")
	flags.StringVar(&supervisor.channel, "channel", releasefeed.Stable, "Canale attendibile")
	flags.StringVar(&feedURL, "feed-url", "", "Indirizzo HTTPS della distribuzione")
	flags.StringVar(&probeURL, "probe", "", "Origine HTTP locale del servizio web")
	flags.StringVar(&supervisor.units.web, "web", "", "Servizio web systemd dell’utente")
	flags.StringVar(&supervisor.units.ssr, "ssr", "", "Servizio SSR systemd dell’utente")
	flags.Func("writer", "Servizio systemd che scrive dati, ripetibile", func(name string) error {
		supervisor.units.writers = append(supervisor.units.writers, name)
		return nil
	})
	flags.Func("module", "Servizio systemd del modulo, ripetibile", func(name string) error {
		supervisor.units.modules = append(supervisor.units.modules, name)
		return nil
	})
	flags.Func("managed-module", "Modulo gestibile dal pannello come ID=UNIT, ripetibile", supervisor.units.setManagedModule)
	flags.DurationVar(&supervisor.timeout, "timeout", time.Hour, "Tempo massimo per un’installazione")
	reconcile := flags.Bool("reconcile", false, "Riconcilia lo stato dopo un recupero operatore già verificato")
	if err := flags.Parse(args); err != nil {
		return help(err)
	}
	if flags.NArg() != 0 || !filepath.IsAbs(supervisor.root) || !filepath.IsAbs(supervisor.env) || *key == "" ||
		!releasefeed.ValidChannel(supervisor.channel) || supervisor.timeout <= 0 {
		return errors.New(usage)
	}
	if runtime.GOOS != "linux" || os.Geteuid() == 0 {
		return errors.New("il supervisore richiede Linux e l’utente systemd del negozio, senza privilegi root")
	}
	supervisor.root, supervisor.keyPath = filepath.Clean(supervisor.root), *key
	if _, err := releasefeed.ReadPublicKey(*key); err != nil {
		return err
	}
	feed, err := releasefeed.FeedURL(feedURL)
	if err != nil {
		return err
	}
	supervisor.feed = feed
	spec, err := readDeploymentEnv(supervisor.env)
	if err != nil {
		return err
	}
	if err := supervisor.units.configure(probeURL, spec.values["APP_URL"]); err != nil {
		return err
	}
	if err := supervisor.units.configureModuleRoot(spec); err != nil {
		return err
	}
	if err := supervisor.units.configureProxy(spec, supervisor.root); err != nil {
		return err
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	return supervisor.serve(ctx, *reconcile, spec.digest)
}

func (s *updateSupervisor) serve(ctx context.Context, reconcile bool, configSHA string) error {
	if err := releasecontrol.CheckInstallation(s.root, false); err != nil {
		return err
	}
	lock, err := releasecontrol.AcquireSupervisor(s.root)
	if err != nil {
		return err
	}
	defer lock.Close()
	state, err := releasecontrol.Load(s.root)
	if err != nil || state.ConfigSHA256 != configSHA || state.Active.Channel != s.channel {
		return errors.New("configurazione del supervisore diversa dall’installazione registrata")
	}
	s.job, err = releaseagent.ReadJob(s.root)
	if err != nil {
		return err
	}
	s.moduleJob, err = readModuleJournal(s.root)
	if err != nil {
		return err
	}
	s.pruneApprovedArchives()
	if s.moduleJob != nil && s.moduleJob.Busy() && s.moduleJob.Phase != releaseagent.Queued && s.moduleJob.Phase != releaseagent.Preparing {
		if err := s.recordModule(*s.moduleJob, releaseagent.Recovery); err != nil {
			return err
		}
	}
	if s.job != nil && s.job.Busy() && s.job.Phase != releaseagent.Queued && s.job.Phase != releaseagent.Preparing {
		if err := s.record(s.job.Proposal, releaseagent.Recovery); err != nil {
			return err
		}
	}
	moduleRecovery := s.moduleJob != nil && s.moduleJob.Phase == releaseagent.Recovery
	if !reconcile && (moduleRecovery || (s.job != nil && s.job.Phase == releaseagent.Recovery)) {
		check, cancel := context.WithTimeout(ctx, 10*time.Second)
		if err := s.units.proxy.Close(check); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		cancel()
	}
	if reconcile {
		if moduleRecovery {
			err = s.reconcileModule(ctx, state, *s.moduleJob)
		} else {
			err = s.reconcile(ctx, state)
		}
		if err != nil {
			return err
		}
	}
	listener, err := supervisorListener(s.root)
	if err != nil {
		return err
	}
	defer listener.Close()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	s.wake = make(chan struct{}, 1)
	if (s.job != nil && (s.job.Phase == releaseagent.Queued || s.job.Phase == releaseagent.Preparing)) ||
		(s.moduleJob != nil && (s.moduleJob.Phase == releaseagent.Queued || s.moduleJob.Phase == releaseagent.Preparing)) {
		s.wake <- struct{}{}
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.work(ctx)
	}()
	server := &http.Server{Handler: s.routes(), ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second}
	ended := make(chan error, 1)
	go func() { ended <- server.Serve(listener) }()
	select {
	case <-ctx.Done():
	case err = <-ended:
	case <-done:
		if ctx.Err() == nil {
			err = errors.New("elaborazione delle richieste interrotta")
		}
	}
	cancel()
	_ = server.Close()
	<-done
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func supervisorListener(root string) (*net.UnixListener, error) {
	path := filepath.Join(root, "control.sock")
	info, err := os.Lstat(path)
	if err == nil {
		if info.Mode()&os.ModeSocket == 0 {
			return nil, errors.New("il percorso del socket è occupato da un file")
		}
		if err := os.Remove(path); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	previousMask := syscall.Umask(0o117)
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	syscall.Umask(previousMask)
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(path, 0o660); err != nil {
		listener.Close()
		return nil, err
	}
	return listener, nil
}

func (s *updateSupervisor) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /status", func(w http.ResponseWriter, _ *http.Request) {
		s.mutex.Lock()
		status := releaseagent.Status{Job: s.job, Accepting: s.accepting()}
		s.mutex.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(status)
	})
	mux.HandleFunc("POST /requests", s.accept)
	mux.HandleFunc("GET /module-operations", s.moduleOperationStatus)
	mux.HandleFunc("POST /module-operations", s.acceptModuleOperation)
	mux.HandleFunc("POST /module-operations/retry", s.retryModule)
	mux.HandleFunc("PUT /module-readiness", s.updateModuleReadiness)
	mux.HandleFunc("POST /module-packages/preview", s.previewModulePackage)
	mux.HandleFunc("POST /module-packages/approval", s.approveModulePackage)
	mux.HandleFunc("POST /module-publishers", s.trustModulePublisher)
	mux.HandleFunc("DELETE /module-publishers", s.revokeModulePublisher)
	return mux
}

func (s *updateSupervisor) accepting() bool {
	if !releasecontrol.InstallationComplete(s.root) {
		return false
	}
	if s.job != nil && (s.job.Busy() || s.job.Phase == releaseagent.Recovery) {
		return false
	}
	if s.moduleJob != nil && (s.moduleJob.Busy() || s.moduleJob.Phase == releaseagent.Recovery) {
		return false
	}
	state, err := releasecontrol.Load(s.root)
	fenced, fenceErr := releasecontrol.Fenced(s.root)
	return err == nil && fenceErr == nil && state.Pending == nil && !fenced && state.Active.Channel == s.channel
}

func (s *updateSupervisor) accept(w http.ResponseWriter, request *http.Request) {
	var proposal releaseagent.Proposal
	if releaseagent.Decode(request.Body, &proposal) != nil || !proposal.Valid() {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if s.job != nil && s.job.Busy() && s.job.Proposal == proposal {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	if !s.accepting() {
		w.WriteHeader(http.StatusConflict)
		return
	}
	state, err := releasecontrol.Load(s.root)
	if err != nil || !newerProposal(proposal, state.Active) {
		w.WriteHeader(http.StatusConflict)
		return
	}
	if err := s.writeJob(releaseagent.Job{Proposal: proposal, Phase: releaseagent.Queued}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusAccepted)
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func newerProposal(proposal releaseagent.Proposal, active releasecontrol.Release) bool {
	return proposal.Sequence > active.Sequence && releasefeed.CompareVersion(proposal.Version, active.Version) > 0
}
