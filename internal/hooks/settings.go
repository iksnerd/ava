package hooks

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const (
	// The idle reminder follows a turn the Stop hook already announced.
	notificationMatcher = "^(?!idle_prompt$)"

	backupSuffix = ".ava-backup"
)

// registration is one of the two hooks ava adds to Claude Code.
type registration struct {
	event, subcommand, script, matcher string
}

var (
	stopHook         = registration{"Stop", "stop", "hook-stop.sh", ""}
	notificationHook = registration{"Notification", "notify", "hook-notify.sh", notificationMatcher}
)

// Status is the command registered for each hook, "" where there is none.
type Status struct {
	Stop, Notification string
}

// SettingsPath is Claude Code's user settings file.
func SettingsPath() (string, error) {
	if dir := os.Getenv("CLAUDE_CONFIG_DIR"); dir != "" {
		return filepath.Join(dir, "settings.json"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find Claude Code's settings: %w", err)
	}
	return filepath.Join(home, ".claude", "settings.json"), nil
}

// Install registers both hooks to run the ava at exe, replacing any earlier
// ava entry so nothing is spoken twice. It reports whether the file changed.
func Install(path, exe string) (bool, error) {
	return edit(path, exe, func(groups []any, hook registration) ([]any, error) {
		return register(groups, hook, exe)
	})
}

// Uninstall removes ava's entries and reports whether the file changed.
func Uninstall(path, exe string) (bool, error) {
	return edit(path, exe, func(groups []any, hook registration) ([]any, error) {
		var kept []any
		for _, value := range groups {
			group, err := parseGroup(value, hook.event)
			if err != nil {
				return nil, err
			}
			others := slices.DeleteFunc(slices.Clone(group.hooks), func(h any) bool { return hook.isAva(h, exe) })
			switch {
			case len(others) == len(group.hooks):
				kept = append(kept, value)
			case len(others) > 0:
				kept = append(kept, group.object.with("hooks", others))
			}
		}
		return kept, nil
	})
}

// ReadStatus reports what is registered. A missing file registers nothing.
func ReadStatus(path, exe string) (Status, error) {
	var status Status
	document, _, err := load(path)
	if err != nil {
		return status, err
	}
	events, err := document.objectAt("hooks", "hooks")
	if err != nil {
		return status, err
	}
	for _, found := range []struct {
		hook    registration
		command *string
	}{{stopHook, &status.Stop}, {notificationHook, &status.Notification}} {
		groups, err := events.arrayAt(found.hook.event)
		if err != nil {
			return status, err
		}
		for _, value := range groups {
			group, err := parseGroup(value, found.hook.event)
			if err != nil {
				return status, err
			}
			for _, h := range group.hooks {
				if found.hook.isAva(h, exe) {
					*found.command = commandOf(h)
				}
			}
		}
	}
	return status, nil
}

// register keeps the first usable place an ava entry already has and drops the
// rest; with none, it appends a group of its own.
func register(groups []any, hook registration, exe string) ([]any, error) {
	command := shellQuote(exe) + " hooks " + hook.subcommand
	entry := object{{"type", "command"}, {"command", command}}
	own := object{{"hooks", []any{entry}}}
	if hook.matcher != "" {
		own = append(object{{"matcher", hook.matcher}}, own...)
	}

	var result []any
	isPlaced := false
	for _, value := range groups {
		group, err := parseGroup(value, hook.event)
		if err != nil {
			return nil, err
		}
		isWantedMatcher := group.matcher == hook.matcher || (hook.matcher == "" && group.matcher == "*")
		var hooks []any
		avaCount := 0
		for _, h := range group.hooks {
			if !hook.isAva(h, exe) {
				hooks = append(hooks, h)
				continue
			}
			avaCount++
			if isPlaced || !isWantedMatcher {
				continue
			}
			isPlaced = true
			// An entry already running this command keeps the user's other
			// fields, such as a timeout.
			if commandOf(h) == command {
				hooks = append(hooks, h)
			} else {
				hooks = append(hooks, entry)
			}
		}
		switch {
		case avaCount == 0:
			result = append(result, value)
		case !isPlaced && avaCount == len(group.hooks):
			result = append(result, own)
			isPlaced = true
		case len(hooks) > 0:
			result = append(result, group.object.with("hooks", hooks))
		}
	}
	if !isPlaced {
		result = append(result, own)
	}
	return result, nil
}

// edit rewrites the two hook events through change, leaving the file alone
// when that changes nothing.
func edit(path, exe string, change func([]any, registration) ([]any, error)) (bool, error) {
	document, original, err := load(path)
	if err != nil {
		return false, err
	}
	before, err := encode(document)
	if err != nil {
		return false, err
	}
	events, err := document.objectAt("hooks", "hooks")
	if err != nil {
		return false, err
	}
	// An empty "hooks" the user wrote stays; one that removing ava's entries
	// emptied goes.
	hadEvents := len(events) > 0
	for _, hook := range []registration{stopHook, notificationHook} {
		groups, err := events.arrayAt(hook.event)
		if err != nil {
			return false, err
		}
		changed, err := change(groups, hook)
		if err != nil {
			return false, err
		}
		switch {
		case len(changed) > 0:
			events = events.with(hook.event, changed)
		case len(groups) > 0:
			events = events.without(hook.event)
		}
	}
	switch {
	case len(events) > 0:
		document = document.with("hooks", events)
	case hadEvents:
		document = document.without("hooks")
	}
	after, err := encode(document)
	if err != nil {
		return false, err
	}
	if bytes.Equal(before, after) {
		return false, nil
	}
	return true, write(path, original, after)
}

// load reads the settings, an empty object when there is no file. original is
// nil then. Errors never quote the file, which can hold secrets.
func load(path string) (document object, original []byte, err error) {
	original, err = os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		if _, linkErr := os.Lstat(path); linkErr == nil {
			return nil, nil, fmt.Errorf("%s is a symlink to a missing file", path)
		}
		return object{}, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	if !json.Valid(original) {
		return nil, nil, fmt.Errorf("%s is not valid JSON; fix it and run this again", path)
	}
	decoder := json.NewDecoder(bytes.NewReader(original))
	decoder.UseNumber()
	value, err := decodeValue(decoder)
	if err != nil {
		return nil, nil, fmt.Errorf("read %s: %w", path, err)
	}
	document, ok := value.(object)
	if !ok {
		return nil, nil, fmt.Errorf("%s does not hold a JSON object", path)
	}
	return document, original, nil
}

// write replaces the file atomically, through a symlink, keeping its mode and
// indentation. The first change keeps a copy of what was there.
func write(path string, original, compact []byte) error {
	target, mode := path, fs.FileMode(0600)
	if original != nil {
		resolved, err := filepath.EvalSymlinks(path)
		if err != nil {
			return err
		}
		info, err := os.Stat(resolved)
		if err != nil {
			return err
		}
		target, mode = resolved, info.Mode().Perm()
		if err := backUp(path+backupSuffix, original, mode); err != nil {
			return fmt.Errorf("back up %s: %w", path, err)
		}
	} else if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}

	var indented bytes.Buffer
	if err := json.Indent(&indented, compact, "", indentOf(original)); err != nil {
		return err
	}
	if original == nil || bytes.HasSuffix(original, []byte("\n")) {
		indented.WriteByte('\n')
	}

	temporary, err := os.CreateTemp(filepath.Dir(target), ".settings-*.json")
	if err != nil {
		return err
	}
	// Gone already once renamed.
	defer os.Remove(temporary.Name())
	_, writeErr := temporary.Write(indented.Bytes())
	err = errors.Join(writeErr, temporary.Chmod(mode), temporary.Sync(), temporary.Close())
	if err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return os.Rename(temporary.Name(), target)
}

func backUp(path string, data []byte, mode fs.FileMode) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if errors.Is(err, fs.ErrExist) {
		return nil
	}
	if err != nil {
		return err
	}
	_, writeErr := file.Write(data)
	return errors.Join(writeErr, file.Close())
}

var indentedLine = regexp.MustCompile(`\n([ \t]+)\S`)

func indentOf(original []byte) string {
	if match := indentedLine.FindSubmatch(original); match != nil {
		return string(match[1])
	}
	return "  "
}

// object is a JSON object with its keys in file order, which a map would lose.
type object []member

type member struct {
	key   string
	value any
}

func decodeValue(decoder *json.Decoder) (any, error) {
	token, err := decoder.Token()
	if err != nil {
		return nil, err
	}
	switch token {
	case json.Delim('{'):
		members := object{}
		for decoder.More() {
			key, err := decoder.Token()
			if err != nil {
				return nil, err
			}
			value, err := decodeValue(decoder)
			if err != nil {
				return nil, err
			}
			name, _ := key.(string)
			members = append(members, member{name, value})
		}
		_, err = decoder.Token()
		return members, err
	case json.Delim('['):
		values := []any{}
		for decoder.More() {
			value, err := decodeValue(decoder)
			if err != nil {
				return nil, err
			}
			values = append(values, value)
		}
		_, err = decoder.Token()
		return values, err
	}
	return token, nil
}

// encode writes value compactly, without escaping <, > and & in commands.
func encode(value any) ([]byte, error) {
	var out bytes.Buffer
	switch v := value.(type) {
	case object:
		out.WriteByte('{')
		for i, m := range v {
			key, err := encode(m.key)
			if err != nil {
				return nil, err
			}
			child, err := encode(m.value)
			if err != nil {
				return nil, err
			}
			if i > 0 {
				out.WriteByte(',')
			}
			out.Write(key)
			out.WriteByte(':')
			out.Write(child)
		}
		out.WriteByte('}')
	case []any:
		out.WriteByte('[')
		for i, element := range v {
			child, err := encode(element)
			if err != nil {
				return nil, err
			}
			if i > 0 {
				out.WriteByte(',')
			}
			out.Write(child)
		}
		out.WriteByte(']')
	default:
		encoder := json.NewEncoder(&out)
		encoder.SetEscapeHTML(false)
		if err := encoder.Encode(v); err != nil {
			return nil, err
		}
		return bytes.TrimSuffix(out.Bytes(), []byte("\n")), nil
	}
	return out.Bytes(), nil
}

// find is the key's value, refusing a key that appears twice: which one
// Claude Code reads is not something to guess while editing.
func (o object) find(key string) (value any, isPresent bool, err error) {
	for _, m := range o {
		if m.key != key {
			continue
		}
		if isPresent {
			return nil, false, fmt.Errorf("%q appears twice in the settings", key)
		}
		value, isPresent = m.value, true
	}
	return value, isPresent, nil
}

func (o object) objectAt(key, name string) (object, error) {
	value, isPresent, err := o.find(key)
	if err != nil || !isPresent {
		return object{}, err
	}
	child, ok := value.(object)
	if !ok {
		return nil, fmt.Errorf("%q in the settings is not an object", name)
	}
	return child, nil
}

func (o object) arrayAt(event string) ([]any, error) {
	value, isPresent, err := o.find(event)
	if err != nil || !isPresent {
		return nil, err
	}
	array, ok := value.([]any)
	if !ok {
		return nil, fmt.Errorf("\"hooks.%s\" in the settings is not an array", event)
	}
	return array, nil
}

// with returns a copy with key set, in place if it is there, else at the end.
func (o object) with(key string, value any) object {
	out := slices.Clone(o)
	for i := range out {
		if out[i].key == key {
			out[i].value = value
			return out
		}
	}
	return append(out, member{key, value})
}

func (o object) without(key string) object {
	return slices.DeleteFunc(slices.Clone(o), func(m member) bool { return m.key == key })
}

type hookGroup struct {
	object  object
	matcher string
	hooks   []any
}

func parseGroup(value any, event string) (hookGroup, error) {
	unexpected := fmt.Errorf("\"hooks.%s\" in the settings holds an entry ava does not understand", event)
	group, ok := value.(object)
	if !ok {
		return hookGroup{}, unexpected
	}
	hooks, _, err := group.find("hooks")
	if err != nil {
		return hookGroup{}, err
	}
	list, ok := hooks.([]any)
	if !ok || slices.ContainsFunc(list, func(h any) bool { _, ok := h.(object); return !ok }) {
		return hookGroup{}, unexpected
	}
	matcher, _, err := group.find("matcher")
	if err != nil {
		return hookGroup{}, err
	}
	text, _ := matcher.(string)
	return hookGroup{group, text, list}, nil
}

func commandOf(hook any) string {
	fields, _ := hook.(object)
	value, _, _ := fields.find("command")
	command, _ := value.(string)
	return command
}

var (
	// `<ava> hooks <event>`, the program quoted or not.
	binaryCommand = regexp.MustCompile(`^\s*('(?:[^']|'\\'')*'|"[^"]*"|\S+)\s+hooks\s+(stop|notify)\s*$`)
	// `bash <checkout>/scripts/hook-*.sh`, as the docs once said to register.
	scriptCommand = regexp.MustCompile(`^\s*(?:(?:/bin/)?(?:ba)?sh\s+)?('[^']*'|"[^"]*"|\S+)\s*$`)
)

func (r registration) isAva(hook any, exe string) bool {
	command := commandOf(hook)
	if match := binaryCommand.FindStringSubmatch(command); match != nil {
		program := unquote(match[1])
		return match[2] == r.subcommand && (filepath.Base(program) == "ava" || program == exe)
	}
	match := scriptCommand.FindStringSubmatch(command)
	if match == nil {
		return false
	}
	script := unquote(match[1])
	if !strings.HasSuffix(script, "/scripts/"+r.script) {
		return false
	}
	// Another project's script of the same name has no speak.sh beside it. A
	// checkout that is gone cannot be asked and its entry only fails, so it goes.
	dir := filepath.Dir(os.ExpandEnv(script))
	if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
		return true
	}
	_, err := os.Stat(filepath.Join(dir, "speak.sh"))
	return err == nil
}

var plainWord = regexp.MustCompile(`^[A-Za-z0-9_./+@-]+$`)

// shellQuote makes path one word for the shell Claude Code runs commands with.
func shellQuote(path string) string {
	if plainWord.MatchString(path) {
		return path
	}
	return "'" + strings.ReplaceAll(path, "'", `'\''`) + "'"
}

func unquote(word string) string {
	if len(word) >= 2 && word[0] == '\'' && word[len(word)-1] == '\'' {
		return strings.ReplaceAll(word[1:len(word)-1], `'\''`, "'")
	}
	return strings.Trim(word, `"`)
}
