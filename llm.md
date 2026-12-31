# Running baumkuchen

Baumkuchen turns Markdown posts into a blog. Readers can choose how much
of each idea to read. This guide is for the agent running the program.
The `llms` setting controls the site's index for readers at `/llms.txt`.

{{.Version}}

## Set up a site

Start in an empty folder. Always use `--yes` to skip questions. Ask the
person before using `baumkuchen init --yes --force` or before publishing.

Create the site and a draft, then run `doctor` to check the setup.

```sh
baumkuchen init --yes
baumkuchen new posts/rivers.md --title Rivers --date 2026-08-14 --tag geography --draft --yes
baumkuchen doctor
```

To create the site elsewhere, use `baumkuchen init --yes [folder]` and
change to that folder before running the other commands.

In the site folder, edit `baumkuchen.yml`. Set `title`, `heading`, `url`,
`lang` and `author`. Leave `url` empty if the public address is unknown.
Run `baumkuchen serve` there to preview the site at the address it prints.

## Write a post

Never overwrite a post. Choose a unique file name in the writing folder.
Use a path relative to the current directory, including the writing folder.
Run `baumkuchen new PATH --title "Post title" --yes` from the site folder.
The `new` command in the setup example prints the path to the draft.

Edit the new file. Keep the front matter between the two lines of dashes.
Below the title, keep at least one depth and remove any unused headings.
Write the whole idea under each heading so each version stands on its own.

```markdown
---
date: 2026-08-14
tag: geography
draft: true
---

# Rivers

{{range .Headings}}# {{.}}
{{end}}```

A heading with one `#` is the title or a depth. Use `##` or more in the text.
Put pictures in `images/` inside the writing folder and link them as
`![A bend in the river](/media/bend.jpg)`.

Either `draft: true` or a folder starting with `_` makes a post a draft.
By default, drafts show on the loopback server and stay out of builds.

Optional front matter includes `pinned: true` for a page at the top of the
index, `depth` for the opening depth (lowercase heading name) and `color`
for the accent. Choose a color from {{.Colors}}.

Use `order` to place pinned pages. The lowest number comes first.
For example, set `pinned: true` in both `about.md` and `colophon.md`.
Give About `order: 1` and Colophon `order: 2`. About comes first.
Pages with the same `order` sort by `date`, newest first. Pages without
`order` come last, also newest first. On a pinned page, `baumkuchen check`
warns if a nonblank `order` is not a whole number. Posts ignore `order`
and always sort by `date`, newest first.

## Publish

When the post is ready, remove `draft: true` and check that the sample
post in `posts/hello.md` belongs on the site.

Set `url` in `baumkuchen.yml` to the public address without a path, such as
`https://name.github.io`. The sitemap, feed, share picture and `llms.txt`
need this address. To include `llms.txt`, also set `llms: true`.
With `robots: block`, the build omits the sitemap and `llms.txt`.

For a GitHub project page at `https://name.github.io/repo/`, set
`base: /repo`. If the host does not serve `/x/index.html` at `/x`,
set `links: slash` so links to posts and tag pages end in `/`.

Check the writing and build the site.

```sh
baumkuchen check
baumkuchen build
```

With the person's approval, upload the contents of the output folder
(`dist` by default) to the host.

## Troubleshoot

First run `baumkuchen doctor --json` to check the settings and folders.
Fix any errors, then run `baumkuchen check --json` to check the posts.
Exit code 0 means success, 1 means something went wrong and 2 means the
command line was wrong.

| Symptom | Cause | Fix |
| --- | --- | --- |
| A post does not show | No depth has text, or the post is a draft | Write under a depth heading, remove `draft: true` and move the post out of any folder starting with `_`. |
| 404 for a link on the host | The host needs a trailing slash | Set `links: slash` and rebuild. |
| Broken styles on a project page | `base` is missing or wrong | Set `base: /repo` for the project folder and rebuild. |
| No favicon | No `favicon` setting and no `favicon.svg` in the posts folder | Set `favicon` to a local file or add `favicon.svg` to the posts folder. |
| No sitemap or feed | `url` is empty | Set `url` to the public address and rebuild. |
| The server does not start | The port is in use | Choose a free port with `baumkuchen serve --addr 127.0.0.1:3000` or change `addr`. |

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
