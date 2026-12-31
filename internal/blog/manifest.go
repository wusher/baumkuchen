// The manifest: the list of the files a build wrote.
//
// A build writes a whole site into one folder. A clean that empties that
// folder cannot tell the files a build made from the files the writer put
// there, so it takes the files of the last build from a list the build left
// behind, and removes those and nothing else.
package blog

import (
	"bytes"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// manifestName is the file in the folder of a build that holds the list of
// the files the build wrote.
const manifestName = ".baumkuchen-build"

// writeManifest writes the list of the files a build wrote.
//
// The list holds one relative path on each line, in the order the files are
// sorted, so the same build always writes the same list.
func writeManifest(dir string, files []string) error {
	if err := checkManifestFile(dir); err != nil {
		return err
	}
	names := append([]string(nil), files...)
	sort.Strings(names)
	var b bytes.Buffer
	for _, name := range names {
		b.WriteString(name)
		b.WriteString("\n")
	}
	return replaceBuildFile(filepath.Join(dir, manifestName), b.Bytes())
}

// replaceBuildFile writes beside the destination and moves the finished file
// into place. A link at the destination is replaced without following it.
func replaceBuildFile(path string, body []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	_, werr := tmp.Write(body)
	merr := tmp.Chmod(0o644)
	cerr := tmp.Close()
	if err := firstError(werr, merr, cerr); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	return nil
}

func firstError(errs ...error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

// checkManifestFile refuses a manifest that is not a plain file.
//
// A manifest that is a link could be read, or written over, as if it were a
// file of the build while it is a file of the writer's, somewhere else. A
// manifest that is not there is fine: it is made by the build.
func checkManifestFile(dir string) error {
	info, err := os.Lstat(filepath.Join(dir, manifestName))
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s in %s is not a plain file: nothing was changed",
			manifestName, dir)
	}
	return nil
}

// readManifest reads the list of the files a build wrote.
//
// A line that is not a plain relative path is a fault, and the whole list
// is refused: a list that cannot be trusted must not be used to remove
// anything.
func readManifest(dir string) ([]string, error) {
	if err := checkManifestFile(dir); err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(filepath.Join(dir, manifestName))
	if err != nil {
		return nil, err
	}
	var names []string
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" {
			continue
		}
		if err := checkManifestName(line); err != nil {
			return nil, err
		}
		names = append(names, line)
	}
	return names, nil
}

// checkManifestName says whether a line in the manifest names a file inside
// the folder of the build that a build could have written.
//
// A name that is absolute, that climbs out of the folder with "..", or that
// is not written in its plain form is refused. So is a name no build writes:
// a build writes the index and the not-found page, the picture on the tab, one
// page in a folder of its own for each post, and the files under static and
// media. A list that names anything else (the writer's notes, the settings,
// the manifest itself) was not made by a build, and nothing is removed on its
// word.
func checkManifestName(name string) error {
	if name == "" {
		return fmt.Errorf("the manifest names an empty file")
	}
	if filepath.IsAbs(name) || strings.HasPrefix(name, "/") {
		return fmt.Errorf("the manifest names %s, which is not inside the build", name)
	}
	for _, part := range strings.Split(filepath.ToSlash(name), "/") {
		if part == ".." {
			return fmt.Errorf("the manifest names %s, which climbs out of the build", name)
		}
	}
	if strings.ContainsRune(name, 0) || path.Clean(name) != name ||
		(filepath.Separator == '\\' && strings.Contains(name, "\\")) {
		return fmt.Errorf("the manifest names %s, which is not a plain path", name)
	}
	if !isBuildFile(name) {
		return fmt.Errorf("the manifest names %s, which no build writes", name)
	}
	return nil
}

// isBuildFile says whether a plain relative path is one a build writes.
func isBuildFile(name string) bool {
	parts := strings.Split(name, "/")
	switch parts[0] {
	case "static", "media":
		return len(parts) > 1
	case "post", "tag":
		return len(parts) == 3 && parts[2] == "index.html" && parts[1] != ""
	}
	if len(parts) != 1 {
		return false
	}
	switch name {
	case "index.html", "404.html", "robots.txt", "llms.txt", "sitemap.xml", "feed.xml", "favicon.svg", "favicon.png", "favicon.ico",
		touchIconName, webmanifestName:
		return true
	}
	return false
}

// manifestTargets gives the files a manifest names that are there to be
// removed.
//
// The folders above a file must be real folders. A folder that is a link
// could point out of the build, and removing a file through it would take
// a file that has nothing to do with the build. The whole list is refused
// when that happens, so nothing is removed at all. A folder that is not a
// folder is refused the same way.
//
// A file that is not there is not a fault: it was removed already, or the
// build never wrote it.
func manifestTargets(dir string, names []string) ([]string, error) {
	var targets []string
	for _, name := range names {
		parts := strings.Split(filepath.ToSlash(name), "/")
		here := dir
		linked := false
		missing := false
		for _, part := range parts[:max(len(parts)-1, 0)] {
			here = filepath.Join(here, part)
			info, err := os.Lstat(here)
			if err != nil {
				missing = true
				break
			}
			if info.Mode()&os.ModeSymlink != 0 {
				linked = true
				break
			}
			if !info.IsDir() {
				return nil, fmt.Errorf("the manifest names %s, and %s is not a folder: "+
					"nothing was removed", name, here)
			}
		}
		if linked {
			return nil, fmt.Errorf("the manifest names %s, and %s is a link: "+
				"nothing was removed", name, here)
		}
		if missing {
			continue
		}
		target := filepath.Join(dir, filepath.FromSlash(name))
		// a name that is a folder is not a file the build wrote; it is
		// refused now, so the clean does not stop half way
		if info, err := os.Lstat(target); err == nil && info.IsDir() {
			return nil, fmt.Errorf("the manifest names %s, and it is a folder: "+
				"nothing was removed", name)
		}
		targets = append(targets, target)
	}
	return targets, nil
}

// removeEmptyFolders removes the folders a removed file was in, as far up as
// they are empty and as far down as the folder of the build.
//
// A folder that still holds anything is left alone, and so is the folder of
// the build itself.
func removeEmptyFolders(dir string, folders []string) error {
	sorted := append([]string(nil), folders...)
	sort.Slice(sorted, func(i, j int) bool {
		return strings.Count(sorted[i], string(filepath.Separator)) >
			strings.Count(sorted[j], string(filepath.Separator))
	})
	for _, folder := range sorted {
		for folder != dir && folder != "" && folder != "." {
			if err := os.Remove(folder); err != nil {
				break // it still holds something, or it is not there
			}
			folder = filepath.Dir(folder)
		}
	}
	return nil
}

// RemoveManifest removes the list of the files a build wrote, when it is
// there. A folder made new for each build has no use for it.
func RemoveManifest(dir string) error {
	err := os.Remove(filepath.Join(dir, manifestName))
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// makeBuildFolder makes the folder of a file the build writes, below root.
func makeBuildFolder(root, folder string) error {
	if err := checkBuildFolder(root, folder); err != nil {
		return err
	}
	return os.MkdirAll(folder, 0o755)
}

// checkBuildFolder checks each folder below root with Lstat. A link there
// could lead out of the build, so the build is refused with the link named,
// and nothing is written through it. The root itself may be a link.
func checkBuildFolder(root, folder string) error {
	rel, err := filepath.Rel(root, folder)
	if err != nil {
		return err
	}
	if rel == "." {
		return nil
	}
	here := root
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		here = filepath.Join(here, part)
		info, err := os.Lstat(here)
		if err != nil {
			if os.IsNotExist(err) {
				break
			}
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%s is a link: the build does not write through a link, "+
				"so nothing was written there. Remove the link and build again", here)
		}
		if !info.IsDir() {
			return fmt.Errorf("%s is not a folder: the build cannot write in it", here)
		}
	}
	return nil
}

// HasBuild reports whether the folder holds a build manifest.
func HasBuild(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, manifestName))
	return err == nil && info.Mode().IsRegular()
}
