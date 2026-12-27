package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/term"

	"linkz/internal/server"
	"linkz/internal/vault"
)

func readPassword(out io.Writer, prompt string) ([]byte, error) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return nil, errors.New("password entry requires an interactive terminal")
	}
	if _, err := fmt.Fprint(out, prompt); err != nil {
		return nil, fmt.Errorf("write password prompt: %w", err)
	}
	password, err := term.ReadPassword(fd)
	_, newlineErr := fmt.Fprintln(out)
	return password, errors.Join(err, newlineErr)
}

func printPasswordHash(name, path string, out io.Writer, prompt func(string) ([]byte, error)) error {
	switch name {
	case "password", "write_password", "admin_password", "linkz_password":
	default:
		return errors.New("-hash-password requires password, write_password, admin_password or linkz_password")
	}
	password, err := prompt("Password: ")
	if err != nil {
		return fmt.Errorf("read password: %w", err)
	}
	defer clear(password)
	if len(password) == 0 || bytes.HasPrefix(password, []byte("$linkz$")) {
		return errors.New("use a non-empty password without the reserved $linkz$ prefix")
	}
	again, err := prompt("Confirm password: ")
	if err != nil {
		return fmt.Errorf("confirm password: %w", err)
	}
	defer clear(again)
	if !bytes.Equal(password, again) {
		return errors.New("passwords do not match")
	}
	var value string
	switch name {
	case "password":
		value = server.DigestPassword(server.ReadUser, string(password))
	case "write_password":
		value = server.DigestPassword(server.WriteUser, string(password))
	case "admin_password":
		value, err = server.AdminPassword(string(password))
	case "linkz_password":
		var key *vault.Key
		if path != "" {
			loaded, _, readErr := readLinkzFile(path, string(password))
			if readErr != nil {
				return readErr
			}
			key = loaded.Key
		}
		value, err = filePassword(string(password), key)
	}
	if err != nil {
		return fmt.Errorf("hash %s: %w", name, err)
	}
	if _, err := fmt.Fprintf(out, "%s = %q\n", name, value); err != nil {
		return fmt.Errorf("write password hash: %w", err)
	}
	return nil
}

// An existing file fixes the salt. A new file needs a fresh salt exactly once.
func filePassword(password string, key *vault.Key) (string, error) {
	if password == "" {
		return "", nil
	}
	if key == nil {
		var err error
		key, err = vault.NewKey(password)
		if err != nil {
			return "", fmt.Errorf("derive file key: %w", err)
		}
	}
	return key.ConfigValue(), nil
}

func validatePassword(name, value string) error {
	if !strings.HasPrefix(value, "$linkz$") {
		return nil
	}
	var err error
	if name == "linkz_password" {
		_, err = vault.NewKey(value)
	} else {
		err = server.ValidatePassword(name, value)
	}
	if err != nil {
		return fmt.Errorf("%w: %s: %w", ErrInvalidConfigValue, name, err)
	}
	return nil
}
