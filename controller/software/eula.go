package software

import (
	"os"
	"path/filepath"
	"strings"

	"emperror.dev/errors"
	"github.com/magiconair/properties"
)

const (
	eulaFileName = "eula.txt"
	eulaURL      = "https://aka.ms/MinecraftEULA"
	defaultEULA  = "#By changing the setting below to TRUE you are indicating your agreement to our EULA (" + eulaURL + ").\neula=false\n"
)

// EULAError is returned when software requires the Minecraft EULA and it is not accepted.
type EULAError struct {
	Path string
}

func (e *EULAError) Error() string {
	if e == nil {
		return "minecraft eula not accepted"
	}
	return "minecraft eula not accepted"
}

// Hint tells the operator how to accept the Minecraft EULA.
func (e *EULAError) Hint() string {
	path := eulaFileName
	if e != nil && e.Path != "" {
		path = e.Path
	}
	return "Set eula=true in " + path + " after reading " + eulaURL
}

// EULAPath returns the software-directory eula.txt path.
func EULAPath(softwareDir string) string {
	return filepath.Join(softwareDir, eulaFileName)
}

// EnsureEULAFile creates softwareDir/eula.txt with eula=false when it is missing.
func EnsureEULAFile(softwareDir string) error {
	if strings.TrimSpace(softwareDir) == "" {
		return errors.New("software directory is empty")
	}
	path := EULAPath(softwareDir)
	if _, err := os.Stat(path); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return errors.Wrap(err, "failed to stat eula.txt")
	}
	if err := os.MkdirAll(softwareDir, 0o700); err != nil {
		return errors.Wrap(err, "failed to create software directory")
	}
	if err := os.WriteFile(path, []byte(defaultEULA), 0o644); err != nil {
		return errors.Wrap(err, "failed to write eula.txt")
	}
	return nil
}

// RequireMinecraftEULA returns an EULAError when sw requires the Minecraft EULA
// and softwareDir/eula.txt does not set eula=true.
func RequireMinecraftEULA(sw *Software, softwareDir string) error {
	if sw == nil || !sw.MinecraftEULA {
		return nil
	}
	if err := EnsureEULAFile(softwareDir); err != nil {
		return err
	}
	path := EULAPath(softwareDir)
	accepted, err := minecraftEULAAccepted(path)
	if err != nil {
		return err
	}
	if !accepted {
		return &EULAError{Path: path}
	}
	return nil
}

func softwareRequiresMinecraftEULA(list []*Software) bool {
	for _, sw := range list {
		if sw != nil && sw.MinecraftEULA {
			return true
		}
	}
	return false
}

func minecraftEULAAccepted(path string) (bool, error) {
	p, err := properties.LoadFile(path, properties.UTF8)
	if err != nil {
		return false, errors.Wrap(err, "failed to read eula.txt")
	}
	value, ok := p.Get("eula")
	if !ok {
		return false, nil
	}
	return strings.EqualFold(strings.TrimSpace(value), "true"), nil
}
