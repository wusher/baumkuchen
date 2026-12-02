package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/wusher/baumkuchen/internal/blog"
	"github.com/wusher/baumkuchen/internal/bundle"
)

// The name of the settings file.
const settingsName = "baumkuchen.yml"

// settings are the settings of one site, and where they came from.
type settings struct {
	// file is what was read.
	file blog.File
	// dir is the folder the settings file is in. A path in the file is read
	// from here, so the same file works wherever it is kept.
	dir string
	// from says where the settings came from, for the log.
	from string
	// bytes is the file as it was read, so that a bundle can carry it.
	bytes []byte
}

// resolve gives the path of a folder named in the settings file.
//
// A path that is absolute is left alone. One that is relative is read from
// the folder the settings file is in, so the settings file and the posts
// travel together.
func (s *settings) resolve(path string) string {
	if path == "" || filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(s.dir, path)
}

// findSettings reads the settings for a run.
//
// The file named on the command line comes first. Then the one in the posts
// folder. Then the one in the working folder. Then the one inside a bundled
// program, which carries the settings it was made with. Last are the defaults
// in the code.
//
// The settings the program was made with are not read. A copy of the program
// does not inherit the site it was built from: a build from a folder that
// holds no settings file is published at the root, and the links it writes
// carry no folder.
//
// A file that is named and is not there is a mistake, and it is reported as
// one. A file that is not named and is not there is not a mistake at all:
// the next place in the list is looked at.
func findSettings(explicit, folder string, bundled fs.FS) (*settings, error) {
	if explicit != "" {
		return readSettings(explicit, filepath.Dir(explicit))
	}
	if folder != "" {
		path := filepath.Join(folder, settingsName)
		if _, err := os.Stat(path); err == nil {
			return readSettings(path, folder)
		}
	}
	if _, err := os.Stat(settingsName); err == nil {
		return readSettings(settingsName, ".")
	}
	if bundled != nil {
		name := bundle.Root + "/" + settingsName
		raw, err := fs.ReadFile(bundled, name)
		if err == nil {
			file, err := blog.Load(raw)
			if err != nil {
				return nil, fmt.Errorf("the settings inside the program: %w", err)
			}
			return &settings{
				file:  file,
				dir:   ".",
				from:  "the settings inside the program",
				bytes: raw,
			}, nil
		}
	}
	// the settings the program was made with are not read: a copy of it does
	// not inherit the site it was built from
	return &settings{
		file:  blog.Defaults(),
		dir:   ".",
		from:  "the defaults in the program",
		bytes: []byte(starterSettings),
	}, nil
}

// readSettings reads one settings file.
func readSettings(path, dir string) (*settings, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	file, err := blog.Load(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &settings{file: file, dir: dir, from: path, bytes: raw}, nil
}

// starterSettings is the settings file the init command writes, and the one
// a bundle carries when there is no settings file to carry.
const starterSettings = `# The settings for this site. Every one of them has a working
# default, so this file can be short, or missing altogether. A flag beats
# what is written here:

#   baumkuchen serve --addr 127.0.0.1:3000

# the name of the site, in the tab and as the wordmark
title: Four Depths

# the line under the wordmark
heading:

# the picture the browser shows on the tab
favicon:

# the folder the markdown is read from
posts: posts

# where the built site is written
dist: dist

# the folder the built site is published in, as in /baumkuchen for a project
# page; leave this empty for a custom domain or a user site
base:

# where the server listens
addr: 127.0.0.1:8080
`

// starterPost is the one post the init command writes, so a new site has a
// page to show. It carries all five depths, and it is the pattern for the
// next one.
const starterPost = `---
tag: hello
---

# Hello

# Sentence

This is the first post of a new site, written at five lengths.

# Paragraph

This is the first post of a new site. It says the same thing five times, each time at a greater length, and the reader picks the length. Change it, or delete it and write your own.

# Short

This is the first post of a new site. A post is one markdown file with five headings in it: Sentence, Paragraph, Short, Medium and Long. Under each heading is the same idea, written at that length.

The reader moves the slider and the page changes length. A post does not have to carry all five, but the check tells you which ones are missing.

# Medium

This is the first post of a new site. A post is one markdown file with five headings in it: Sentence, Paragraph, Short, Medium and Long. Under each heading is the same idea, written at that length.

The lines at the top of the file are the front matter. A date is written as 2026-01-31; without one, the time of the file is used. A line that says draft: true holds the post back from the built site.

Pictures go in a folder named images beside the posts, and a post asks for one at /media/ and its name.

# Long

This is the first post of a new site. A post is one markdown file with five headings in it: Sentence, Paragraph, Short, Medium and Long. Under each heading is the same idea, written at that length.

The lines at the top of the file are the front matter. A date is written as 2026-01-31; without one, the time of the file is used. A line that says draft: true holds the post back from the built site.

Pictures go in a folder named images beside the posts, and a post asks for one at /media/ and its name.

Three commands do the rest. The serve command shows the site on this machine and refreshes the page when a file changes. The check command says what is wrong with the posts. The build command writes the site as plain files, ready to publish.
`
