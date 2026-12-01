package procfs

import (
	"bufio"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type ErrorKind string

const (
	NotPresent       ErrorKind = "not_present"
	PermissionDenied ErrorKind = "permission_denied"
	Malformed        ErrorKind = "malformed"
)

type SourceError struct {
	Kind ErrorKind
	Path string
	Err  error
}

func (e *SourceError) Error() string {
	return fmt.Sprintf("%s %s: %v", e.Kind, e.Path, e.Err)
}

func (e *SourceError) Unwrap() error { return e.Err }

func sourceError(path string, err error) error {
	kind := Malformed
	switch {
	case errors.Is(err, os.ErrNotExist):
		kind = NotPresent
	case errors.Is(err, os.ErrPermission):
		kind = PermissionDenied
	}
	return &SourceError{Kind: kind, Path: path, Err: err}
}

func NewSourceError(path string, err error) error {
	return sourceError(path, err)
}

func NewMalformedError(path string, err error) error {
	return &SourceError{Kind: Malformed, Path: path, Err: err}
}

func malformed(path string, err error) error {
	return NewMalformedError(path, err)
}

func ReadFile(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(data)), nil
}

func ReadSysctlString(root, path string) (string, error) {
	fullPath := filepath.Join(root, path)
	value, err := ReadFile(fullPath)
	if err != nil {
		return "", sourceError(fullPath, err)
	}
	if value == "" {
		return "", malformed(fullPath, errors.New("empty value"))
	}
	return value, nil
}

func ReadSysctlInt(root, path string) (int, error) {
	value, err := ReadSysctlString(root, path)
	if err != nil {
		return 0, err
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0, malformed(filepath.Join(root, path), err)
	}
	return parsed, nil
}

func ReadSysctlInt64(root, path string) (int64, error) {
	value, err := ReadSysctlString(root, path)
	if err != nil {
		return 0, err
	}
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return 0, malformed(filepath.Join(root, path), err)
	}
	return parsed, nil
}

type PSIValues struct {
	Some10 float64
	Some60 float64
	Full10 float64
	Full60 float64
}

func ReadPSI(path string) (PSIValues, error) {
	file, err := os.Open(path)
	if err != nil {
		return PSIValues{}, sourceError(path, err)
	}
	defer func() { _ = file.Close() }()

	var values PSIValues
	foundSome := false
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 || (fields[0] != "some" && fields[0] != "full") {
			return PSIValues{}, malformed(path, fmt.Errorf("invalid PSI line %q", line))
		}
		for _, field := range fields[1:] {
			key, rawValue, ok := strings.Cut(field, "=")
			if !ok {
				return PSIValues{}, malformed(path, fmt.Errorf("invalid PSI field %q", field))
			}
			value, err := strconv.ParseFloat(rawValue, 64)
			if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
				return PSIValues{}, malformed(path, fmt.Errorf("invalid or non-finite PSI field %q", field))
			}
			switch fields[0] + "." + key {
			case "some.avg10":
				values.Some10 = value
				foundSome = true
			case "some.avg60":
				values.Some60 = value
			case "full.avg10":
				values.Full10 = value
			case "full.avg60":
				values.Full60 = value
			}
		}
		if fields[0] == "some" {
			foundSome = true
		}
	}
	if err := scanner.Err(); err != nil {
		return PSIValues{}, malformed(path, err)
	}
	if !foundSome {
		return PSIValues{}, malformed(path, errors.New("PSI some line not found"))
	}
	return values, nil
}
