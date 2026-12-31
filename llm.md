# Running baumkuchen

Baumkuchen turns Markdown posts into a blog. Readers can choose how much
of each idea to read. This guide is for the agent running the program.
The `llms` setting controls the site's index for readers at `/llms.txt`.

{{.Version}}

## Set up a site

Run `baumkuchen init --yes [folder]`. Omit the folder for the current
directory. Always use `--yes` to skip questions. Ask the person before
using `baumkuchen init --yes --force` or before publishing.

In the site folder, edit `baumkuchen.yml`. Set `title`, `heading`, `url`,
`lang` and `author`. Leave `url` empty if the public address is unknown.
Run `baumkuchen serve` there to preview the site at the address it prints.

## Write a post

Never overwrite a post. Choose a unique file name in the writing folder.
Use a path relative to the current directory, including the writing folder.
Run `baumkuchen new PATH --title "Post title" --yes` from the site folder.
For example, this creates a draft and prints its path.

```sh
baumkuchen new posts/rivers.md --title "Why rivers bend" --date 2026-08-14 --tag geography --draft --yes
```

Edit the new file. Keep the front matter between the two lines of dashes.
Below the title, keep at least one depth and remove any unused headings.
Write the whole idea under each heading so each version stands on its own.

```markdown
---
date: 2026-08-14
tag: geography
draft: true
---

# Why rivers bend

{{range .Headings}}# {{.}}
{{end}}```

A heading with one `#` is the title or a depth. Use `##` or more in the text.
Put pictures in `images/` inside the writing folder and link them as
`![A bend in the river](/media/bend.jpg)`.

Either `draft: true` or a folder starting with `_` makes a post a draft.
By default, drafts show on the loopback server and stay out of builds.
Use `baumkuchen check` to check the writing.

Optional front matter includes `pinned: true` for a page at the top of the
index, `depth` for the opening depth (lowercase heading name) and `color`
for the accent. Choose a color from {{.Colors}}.

## Settings

In `baumkuchen.yml`, write one `key: value` per line.

| Key | Default | Permitted values |
| --- | --- | --- |
{{range .Settings}}| `{{.Name}}` | `{{.Default}}` | {{.Values}} |
{{end}}
## Commands

Brackets mark optional arguments. Global flags work with every command.

```text
{{.Commands}}```
