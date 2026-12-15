package shopmodules

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/joho/godotenv"

	"app/internal/tenantbox"
)

func BindSettings(root string, entry Entry, path string) (*Binding, error) {
	info, err := VerifyEntry(root, entry)
	if err != nil {
		return nil, err
	}
	dir := Directory(root, entry)
	if err := VerifyDescriptor(dir, info.Descriptor); err != nil {
		return nil, err
	}
	raw, err := ReadPrivate(path, 8192)
	if err != nil {
		return nil, err
	}
	env, err := moduleEnv(entry.ID, raw)
	if err != nil {
		return nil, err
	}
	policy, err := checkPolicy(dir, env)
	if err != nil {
		return nil, err
	}
	return &Binding{Path: path, Digest: Digest(raw), Policy: policy}, nil
}

var paymentEnvKey = regexp.MustCompile(`^PAYMENT_[A-Z0-9_]+$`)

func moduleEnv(id string, raw []byte) ([]string, error) {
	values, err := godotenv.Parse(bytes.NewReader(raw))
	if err != nil {
		return nil, errors.New("configurazione privata del modulo non valida")
	}
	env := []string{"LANG=C"}
	keys := []string{"STRIPE_ACCOUNT_ID", "STRIPE_SECRET_KEY", "STRIPE_WEBHOOK_SECRET", "STRIPE_PUBLISHABLE_KEY"}
	if id != Stripe {
		keys = slices.Sorted(maps.Keys(values))
		for _, key := range keys {
			if !paymentEnvKey.MatchString(key) {
				return nil, errors.New("le impostazioni del modulo di pagamento devono iniziare con PAYMENT_")
			}
		}
	}
	for _, key := range keys {
		env = append(env, key+"="+values[key])
	}
	return env, nil
}

func SettingsEnv(entry Entry) ([]string, error) {
	binding := entry.Settings
	if binding == nil {
		return nil, ErrUnavailable
	}
	raw, err := ReadPrivate(binding.Path, 8192)
	if err != nil || Digest(raw) != binding.Digest {
		return nil, errors.New("la configurazione del modulo è cambiata, ripristina il file originale o disabilita e riabilita il modulo a servizi fermi")
	}
	env, err := moduleEnv(entry.ID, raw)
	if entry.ID == Stripe && binding.Policy.ElementsKey == "" {
		// A publishable key only takes effect when the operator binds the settings again.
		env = slices.DeleteFunc(env, func(value string) bool { return strings.HasPrefix(value, "STRIPE_PUBLISHABLE_KEY=") })
	}
	return env, err
}

func VerifyDescriptor(dir string, expected Descriptor) error {
	var descriptor Descriptor
	if err := describe(dir, "--describe-module", []string{"LANG=C"}, &descriptor); err != nil {
		return err
	}
	if expected.ID == Configurator {
		var contract ExtensionContract
		if err := describe(dir, "--describe-extension", []string{"LANG=C"}, &contract); err != nil || !contract.compatible(expected) {
			return ErrContract
		}
	}
	if descriptor != expected {
		return errors.New("il binario del modulo dichiara un contratto diverso dal manifest")
	}
	return nil
}

func checkPolicy(dir string, env []string) (Policy, error) {
	var policy Policy
	if err := describe(dir, "--describe-config", env, &policy); err != nil {
		return Policy{}, err
	}
	if !policy.Valid() {
		return Policy{}, errors.New("contratto commerciale del modulo non valido")
	}
	return policy, nil
}

func VerifySettings(dir string, env []string, policy Policy) error {
	actual, err := checkPolicy(dir, env)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(actual, policy) {
		return errors.New("il modulo ha cambiato l’identità o le condizioni del provider")
	}
	return nil
}

func describe(dir, flag string, env []string, value any) error {
	return describeInBox(dir, flag, env, value, tenantbox.Limits{})
}
func describeInBox(dir, flag string, env []string, value any, limits tenantbox.Limits) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, filepath.Join(dir, Executable), flag)
	command.Dir, command.Env = dir, env
	if err := limits.Wrap(command, tenantbox.Files{}); err != nil {
		return err
	}
	var output boundedOutput
	command.Stdout = &output
	command.WaitDelay = time.Second
	if err := command.Run(); err != nil || json.Unmarshal(output.buffer.Bytes(), value) != nil {
		return fmt.Errorf("il modulo non supera il controllo %s", flag)
	}
	return nil
}

type boundedOutput struct{ buffer bytes.Buffer }

func (w *boundedOutput) Write(value []byte) (int, error) {
	if w.buffer.Len()+len(value) > 4096 {
		return 0, errors.New("descrittore del modulo troppo grande")
	}
	return w.buffer.Write(value)
}
