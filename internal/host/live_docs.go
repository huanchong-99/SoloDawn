package host

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// liveDocsAtOnce is how many documents one command can have written. One that
// changed more checked them out or unpacked them.
const liveDocsAtOnce = 8

// A docList is the documents in a folder by their names, each with what shows
// that it was changed. Two lists are compared, instead of asking which file
// is newer than the command, because a file that is moved or copied can keep
// its time.
type docList map[string]docState

type docState struct{ time, size int64 }

// listDocs searches folder for documents. told are names it lists as well,
// wherever they are in the folder.
func listDocs(folder string, told []string) docList {
	docs := docList{}
	filepath.WalkDir(folder, func(file string, entry fs.DirEntry, err error) error {
		switch {
		case err != nil: // it is gone, or closed to this user
		case entry.IsDir() && holdsNoDocs(folder, file):
			return filepath.SkipDir
		case entry.Type().IsRegular() && documentFile(entry.Name()):
			name, _ := filepath.Rel(folder, file)
			docs.add(folder, filepath.ToSlash(name))
		}
		return nil
	})
	for _, name := range told {
		docs.add(folder, name)
	}
	return docs
}

// holdsNoDocs names the folders in root that are not searched: those that
// tools fill, not the AI, and root itself when the user's home folder is in it
// or is it. What else lies there is not the AI's, and macOS asks the person at
// the computer before a program may look into some of it, which the turn would
// wait for.
func holdsNoDocs(root, folder string) bool {
	if folder == root {
		home, _ := filepath.EvalSymlinks(userHome()) // as root is
		return within(root, home)
	}
	name := filepath.Base(folder)
	return strings.HasPrefix(name, ".") || name == "node_modules"
}

// add notes how a document is now, if it is there. It asks for the file
// itself: what a folder's listing says of it can be out of date on Windows.
func (l docList) add(folder, name string) {
	if info, err := os.Stat(filepath.Join(folder, name)); err == nil {
		l[name] = docState{info.ModTime().UnixNano(), info.Size()}
	}
}

// changed is the names of the documents in l that are new since before or
// differ from it, in their order.
func (l docList) changed(before docList) []string {
	var names []string
	for _, name := range slices.Sorted(maps.Keys(l)) {
		if l[name] != before[name] {
			names = append(names, name)
		}
	}
	return names
}

// list searches the folder of an AI for the session of a task. The documents
// its home was told of are in the list wherever they are: they are the ones
// that a person can correct. A group session gets no list: it changes no
// file, and would claim those of a task that runs in the same folder.
func (lp *livePart) list(s Session) docList {
	if s.Task == "" {
		return nil
	}
	var told []string
	lp.mu.Lock()
	for key := range lp.queueLocked(s).docs {
		if key.member == s.Member {
			told = append(told, key.name)
		}
	}
	lp.mu.Unlock()
	return listDocs(s.Folder, told)
}

// wrote puts the documents that were changed since the folder was last looked
// at after steps, and counts them as edits. Outside of a task's turn it finds
// none.
func (lp *livePart) wrote(s Session, steps []liveStep) []liveStep {
	lp.mu.Lock()
	before := lp.docs[s.SessionKey]
	lp.mu.Unlock()
	if before == nil {
		return steps
	}
	now := lp.list(s)
	names := now.changed(before)
	lp.mu.Lock()
	defer lp.mu.Unlock()
	q := lp.queueLocked(s)
	if len(names) > liveDocsAtOnce {
		names = slices.DeleteFunc(names, func(name string) bool { return q.docs[liveDocKey{s.Member, name}] == nil })
	}
	for _, name := range names {
		_, there := before[name]
		steps = q.changed(s, name, there, "", steps)
	}
	lp.docs[s.SessionKey] = now
	lp.edits[s.SessionKey] += len(names)
	return steps
}

// edited puts the steps of a document around that of its edit, which the next
// look at the folder does not find again. The look after a command that ran
// beside the edit may have found and counted it already.
func (lp *livePart) edited(s Session, name, before string, edit []liveStep) []liveStep {
	now := docList{}
	now.add(s.Folder, name)
	lp.mu.Lock()
	defer lp.mu.Unlock()
	docs := lp.docs[s.SessionKey]
	was, there := docs[name]
	if there && now[name] == was {
		lp.edits[s.SessionKey]--
	}
	if docs != nil {
		maps.Copy(docs, now)
	}
	return lp.queueLocked(s).changed(s, name, there || before != "", before, edit)
}
