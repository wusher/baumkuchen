package main

import (
	_ "embed"
	"fmt"
	"reflect"
	"strings"
	"text/template"

	"github.com/wusher/baumkuchen/internal/blog"
)

//go:embed llm.md
var guideText string

type guideSetting struct {
	Name, Default, Values string
}

func guideSettings() []guideSetting {
	values := map[string]string{
		"title":       "site name",
		"lang":        "language tag such as en or de-CH",
		"author":      "author name or empty",
		"heading":     "home page heading or empty",
		"description": "text for search results",
		"image":       "file name in images/ or empty",
		"favicon":     "local file path or empty",
		"posts":       "folder with the writing",
		"dist":        "folder for the built site",
		"url":         "HTTP or HTTPS origin without a path, or empty",
		"base":        "path such as /blog or empty for the root",
		"links":       blog.LinksBare + " or " + blog.LinksSlash + " or empty",
		"robots":      blog.RobotsAllow + " or " + blog.RobotsBlock,
		"ai_training": blog.AITrainingAllow + " or " + blog.AITrainingBlock + " or empty",
		"llms":        "true (requires url) or false",
		"addr":        "host:port",
	}

	defaults := reflect.ValueOf(blog.Defaults())
	var rows []guideSetting
	for i := range defaults.NumField() {
		name := defaults.Type().Field(i).Tag.Get("yaml")
		value := fmt.Sprint(defaults.Field(i).Interface())
		if value == "" {
			value = `""`
		}
		rows = append(rows, guideSetting{name, value, values[name]})
	}
	return rows
}

// guideCommands keeps the help order and makes every example safe to run
// without a terminal.
func guideCommands() string {
	var b strings.Builder
	for _, c := range commandList() {
		usage := strings.TrimSpace(c.usage)
		if c.name == "init" || c.name == "new" {
			usage = strings.Replace(usage, "[flags]", "--yes [flags]", 1)
		}
		fmt.Fprintf(&b, "%s\n%s\n", usage, flagLines(c.flags))
	}
	b.WriteString("Global flags\n")
	b.WriteString(flagLines(globalFlags))
	return b.String()
}

func (w *work) llm() error {
	guide, err := template.New("llm").Parse(guideText)
	if err != nil {
		return err
	}
	return guide.Execute(w.out, struct {
		Version  string
		Headings []string
		Colors   string
		Settings []guideSetting
		Commands string
	}{
		Version:  versionLine(),
		Headings: blog.DepthHeadings(),
		Colors:   strings.Join(blog.ColorNames(), ", "),
		Settings: guideSettings(),
		Commands: guideCommands(),
	})
}
