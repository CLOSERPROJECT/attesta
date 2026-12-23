package signing

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
)

const keySetting = "PASSPORT_SIGNING_KEY"

// localKeyFile is empty outside a checkout.
func localKeyFile() string {
	root := env("ATTESTA_ROOT_DIR")
	if root == "" {
		return ""
	}
	return filepath.Join(root, ".env.signing")
}

// MakeLocalKey gives a developer's checkout a test key that FromEnv finds, unless a key is set
// or the file is there already, whatever it holds. A deployment must not call it: the file is
// lost with the container, and with it the proof of every Passport.
func MakeLocalKey() error {
	file := localKeyFile()
	if file == "" || env(keySetting) != "" {
		return nil
	}
	if _, err := os.Lstat(file); err == nil {
		return nil
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return err
	}
	// Only its owner can read what CreateTemp makes.
	draft, err := os.CreateTemp(filepath.Dir(file), filepath.Base(file)+".*")
	if err != nil {
		return err
	}
	defer os.Remove(draft.Name())
	_, err = fmt.Fprintf(draft, "# test key, for this checkout only\n%s=%s\n", keySetting, base64.StdEncoding.EncodeToString(der))
	if err := errors.Join(err, draft.Close()); err != nil {
		return err
	}
	// Unlike a rename, a link never replaces the key that another process made meanwhile.
	if err := os.Link(draft.Name(), file); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	log.Printf("Passports of this checkout are signed with the test key in %s", file)
	return nil
}

// localKey is empty when there is none that publicOrigin can use.
func localKey(publicOrigin string) (string, error) {
	file := localKeyFile()
	if file == "" {
		return "", nil
	}
	content, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	key := ""
	for line := range strings.Lines(string(content)) {
		if value, ok := strings.CutPrefix(line, keySetting+"="); ok {
			key = strings.TrimSpace(value)
		}
	}
	if key == "" {
		return "", nil
	}
	if _, ok := parsePrivateKey(key); !ok {
		return "", fmt.Errorf("%s does not hold a key that can be used: delete it to get a new one", file)
	}
	// Nobody chose this key, so it must not stop a server that can do without.
	if _, err := didOf(publicOrigin); err != nil {
		log.Printf("the test key of this checkout is not used: PUBLIC_BASE_URL %v", err)
		return "", nil
	}
	return key, nil
}
