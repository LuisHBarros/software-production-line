package route

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"github.com/LuisHBarros/software-production-line/spl/internal/artifacts"
)

// UserConfig has the settings of the person.
type UserConfig struct {
	File     string    // empty if there is no home directory
	Default  []Route   // nil without a default
	Warnings []Problem // the keys that spl does not know
}

// userFile is config.toml. A key that is not here is a warning.
type userFile struct {
	Route struct {
		Default *defaultRoute `toml:"default"`
	} `toml:"route"`
}

// defaultRoute reads itself, because the library then knows the line of a malformed route.
type defaultRoute struct{ candidates []Route }

var errDefault = errors.New(malformed("route.default"))

func (d *defaultRoute) UnmarshalText(text []byte) error {
	if d.candidates = parse(string(text)); d.candidates == nil {
		return errDefault
	}
	return nil
}

// ReadUser reads ~/.config/spl/config.toml. Without the file there is no default.
func ReadUser() (UserConfig, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return UserConfig{}, nil // then there is no such file either
	}
	config := UserConfig{File: filepath.Join(home, ".config", "spl", "config.toml")}
	text, err := os.ReadFile(config.File)
	if errors.Is(err, fs.ErrNotExist) {
		return config, nil
	}
	if err != nil {
		return UserConfig{}, err
	}
	var file userFile
	err = toml.NewDecoder(bytes.NewReader(text)).DisallowUnknownFields().Decode(&file)
	var unknown *toml.StrictMissingError
	if errors.As(err, &unknown) {
		for _, key := range unknown.Errors {
			line, _ := key.Position()
			config.Warnings = append(config.Warnings,
				Problem{artifacts.Source{File: config.File, Line: line}, "unknown key " + strings.Join(key.Key(), ".")})
		}
	} else if err != nil {
		return UserConfig{}, Problems{config.problem(err)}
	}
	if file.Route.Default != nil {
		if config.Default = file.Route.Default.candidates; config.Default == nil { // a table
			return UserConfig{}, Problems{config.problem(errDefault)}
		}
	}
	return config, nil
}

// problem is an error of the library, with its line if it has one.
func (c UserConfig) problem(err error) Problem {
	found := Problem{artifacts.Source{File: c.File}, strings.TrimPrefix(err.Error(), "toml: ")}
	var decode *toml.DecodeError
	if errors.As(err, &decode) {
		found.Line, _ = decode.Position()
	}
	// The rest of this message has only names of the code.
	if what, _, wrong := strings.Cut(found.Text, " into struct field "); wrong {
		found.Text = what + " here"
	}
	return found
}
