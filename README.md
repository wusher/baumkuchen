# Baumkuchen

A static site generator for a blog that carries the same idea at up to five
lengths: one sentence, one paragraph, three paragraphs, a page, three pages.
The reader moves between the lengths a post has, with a slider.

The program is one file. The templates, the stylesheet and the script are
built into it, so a copy of it runs anywhere: it needs the folder it was made
in for nothing at all.

The writing is not built into it. The writing is the work, and it stays where
the writer keeps it. The program is told where it is.

**See it run:** the test blog is live at
<https://wusher.github.io/baumkuchen/>.

![A post at its Long depth, with the depth slider](docs/screenshot.png)

The header stays at the top of the window. Past the slider on the page, the
slider comes into the header, so the depth can change at any point of a long
text.

![A long post read far down, with the slider in the sticky header](docs/screenshot-sticky.png)

## The short version

    make setup                                      # the Go modules, and the link to the writing
    make release                                    # ./build/baumkuchen, with its name in it
    ./build/baumkuchen build ~/blog -o out          # the static site, written into out/

Those three lines are the whole of it: one program that reads a folder of
markdown and writes a site of plain files. The files go to any static host.
The same program can serve the site while you write.

`make setup` asks where the writing lives when `./posts` does not point at a
folder yet, and stops with the line to type when there is nobody there to ask.
`scripts/link-posts.sh ~/blog` makes the link without a question. It replaces
a link that points nowhere, but it never removes a regular file named `posts`:
it stops and leaves the file as it is.

## The commands

The program has a command for each thing it does. The command comes first; the
path and the flags may come in any order after it.

    baumkuchen serve ~/blog          # the live site, on the loopback address
    baumkuchen build ~/blog -o out   # the static site, written into out/
    baumkuchen check ~/blog          # what is wrong with the writing
    baumkuchen check --json ~/blog   # the same report, as JSON
    baumkuchen doctor ~/blog         # where the settings and posts come from
    baumkuchen bundle ~/blog -o one  # one file with the program and the writing in it
    baumkuchen init my-blog          # the settings file and a first post
    baumkuchen new posts/rivers.md --title "Why rivers meander" --tag geography --yes
    baumkuchen llm                   # the guide for a coding agent
    baumkuchen version               # which build this is
    baumkuchen help                  # the same help, as a command

`serve` is the one that stands in for the others: `baumkuchen ~/blog` and
`baumkuchen serve ~/blog` are the same command.

Tell a coding agent to run `baumkuchen llm` for a Markdown guide to setting
up a site and writing posts. `baumkuchen llm` works even without a settings
file. The `--help` of the program and of each command points the agent to
`baumkuchen llm`. The separate `llms` setting publishes `/llms.txt` for
readers of the site.

Every command understands `--config PATH`, `--quiet` and `--help`. Each
command has flags of its own, and `baumkuchen <command> --help` lists them.
`baumkuchen help <command>` gives the same list.

**The codes.** 0 when all went well, 1 when something went wrong, and 2 when
the command line itself was wrong. A flag that is gone says what to write
instead, and leaves with 2:

    $ baumkuchen -export out
    baumkuchen: -export is gone: use baumkuchen build -o DIR

## The two ways to run it

**The static site.** The build writes the whole site as plain files and stops.

    ./build/baumkuchen build ~/blog -o out

**The live site.** The server answers on an address and rereads the writing
when a file changes, so you can edit a post and refresh the page. Give
`--open` and the browser opens on it by itself; `--open=false` keeps it shut.
Ctrl+C stops it cleanly.

    ./build/baumkuchen serve ~/blog --addr 127.0.0.1:8080 --open

Both work the same whether the writing is in a folder or inside the program.

**A new site.** Answer five questions, or give `--yes` (`-y`) to take all
the defaults without reading input.

    $ baumkuchen init my-blog
    Site title [My blog]:
    Description (optional):
    Author (optional): Ada
    Language [en]:
    Public address (optional): https://ada.github.io/my-blog

Press Enter to keep the title from the folder name, the default description,
no author, English and no public address. If the address includes a folder,
the program puts the folder in `base` and the rest in `url`.

The program lists what it wrote or made, then prints the commands to open
the site, start another post and check the setup.

    my-blog/baumkuchen.yml
    my-blog/posts/
    my-blog/posts/images/
    my-blog/posts/hello.md

    baumkuchen serve my-blog --open
    baumkuchen new my-blog/posts/my-first-post.md
    baumkuchen doctor my-blog

Keep pictures in `posts/images/`. The first post shows all five depths.
If `baumkuchen.yml` is already there, give `--force` to replace the settings.
Even with `--force`, the program leaves an existing post alone.

## A new post

Give `baumkuchen new PATH` a file name relative to the current folder. It adds
`.md` if you leave it off and makes any missing folders. You can start without
a settings file.

    $ baumkuchen new posts/why-rivers-meander.md
    Title [Why rivers meander]:
    Date [2026-12-30]:
    Tag (optional): geography
    Draft? [Y/n]:
    posts/why-rivers-meander.md

Press Enter to keep the title from the file name, today's local date, no tag
and a draft. In the title, hyphens and underscores become spaces and the first
letter is capitalized. Write the date as `YYYY-MM-DD`. Answer `y` or `n` for a
draft (`yes` and `no` work too, in either case). The five depths start empty.
An empty depth does not publish.

Each flag answers one question. Use `--title TEXT`, `--date YYYY-MM-DD`,
`--tag TEXT` and `--draft` or `--draft=false`. Give `--tag ""` for no tag.
The command asks the remaining questions in order. Add `--yes` or `-y` to
take their defaults without reading standard input.

    baumkuchen new posts/rivers.md --title "Why rivers meander" --tag geography --yes

A bad date or a line break in the title on the command line gives code 2
before the first question and leaves no file.

The questions go to stderr even with `--quiet`. On success the command prints
only the path to stdout and exits with 0. It never overwrites a file. An
existing file or folder gives code 1 before the first question. If input ends
early, the command exits with 1 and writes no file. A missing path, an extra
path or an extension other than `.md` gives code 2.

## Where the writing comes from

The first one that is given wins: the folder named on the command line, then
the environment, then the `posts:` line in the settings file. A program that
carries its writing carries the writing with it: the `posts:` line in the
settings inside it is not used, and the writing comes from the program.

    ./build/baumkuchen ~/blog                    # a folder, as an argument
    BAUMKUCHEN_POSTS=~/blog ./build/baumkuchen  # the same, from the environment
    ./build/baumkuchen --config my.yml ~/blog   # with other settings

Name one folder only, as the argument. A folder that is not there is reported
by name, rather than quietly giving an empty site. A folder whose name is the
name of a command — `build`, `check`, `serve`, `new` — is written with a path in
front of it. Write `./new` for the folder. Bare `new` runs the command.

### One file with the writing inside

A copy of the program with the writing in it is made on purpose, by naming the
folder to put in. Nothing is ever put inside a program by accident.

    make bundle CONTENT=~/blog               # ./build/baumkuchen-bundle
    ./build/baumkuchen bundle ~/blog -o one  # the same, without the Makefile
    ./build/baumkuchen-bundle build -o out   # the site, from the one file

That one file builds the site and serves it, with nothing else on the machine:
the writing, the templates, the stylesheet and the settings are all in it.

The picture on the tab travels with it. A `favicon:` line in the settings
names a file on the disk of the writer, so that file is put inside the program
and the settings inside name it there. The program reads the picture from
inside itself, and not from the disk of the machine it runs on. A picture
that is not there stops the bundle and is named.

## Install

With Go on the machine, one line installs it from anywhere:

    go install github.com/wusher/baumkuchen@v0.0.1

Or keep it as a tool of the site's own module, and run it with `go tool`:

    go get -tool github.com/wusher/baumkuchen@v0.0.1
    go tool baumkuchen build

`baumkuchen version` then prints the tag, as in
`baumkuchen v0.0.1 (none, unknown)`.

From a clone of the repository:

    make install                       # ~/.local/bin/baumkuchen
    baumkuchen ~/blog

Make sure `~/.local/bin` is on your `PATH`. Only the program is installed; the
writing stays in the folder you choose. Override `PREFIX` for another
location, or use `DESTDIR` to stage an installation for packaging:

    make install PREFIX=/usr/local DESTDIR=/tmp/package

## The build

    make build        # ./baumkuchen, for the work in progress
    make release      # ./build/baumkuchen, with the version in it
    make releases     # the same, for linux, darwin and windows, on both chips
    make smoke        # prove the program stands on its own

`make releases` also writes `build/sha256sums.txt`, so a downloaded copy can
be checked against the build.

`make release` writes the name of the build into the program, so a copy can
say which one it is:

    ./build/baumkuchen version
    baumkuchen v1.2.3 (a1b2c3d, 2026-09-01T10:00:00Z)

The build is the same every time, given the same source and the same tool
chain. `SOURCE_DATE_EPOCH` fixes the day, so two builds on two days give the
same file:

    SOURCE_DATE_EPOCH=1759312800 make release

`make smoke` is the check that matters: it copies the finished program out of
the repository, writes some posts for the test, builds the site, serves it,
changes a post and sees the change, and does the same with a copy that has the
writing inside. The tests in the repository do the same in Go.

### A release

A pushed version tag publishes the program as a GitHub release:

    git tag v1.2.3 && git push origin v1.2.3

For the first release, `v0.0.1`, check first that `go test ./...` passes on
master, because the release workflow runs the tests and a failing test
publishes nothing. Then, from the merged master commit:

    git tag v0.0.1 && git push origin v0.0.1

When the workflow is done, check that the release holds
`baumkuchen_*_linux_amd64.tar.gz` and `sha256sums.txt`, and that
`go install github.com/wusher/baumkuchen@v0.0.1 && baumkuchen version`
prints `v0.0.1`.

`.github/workflows/release.yml` runs the format, the vet, the tests and the
smoke test first, so a broken tag publishes nothing. Then GoReleaser builds
the program for linux, darwin and windows on both chips, and the release holds
a `tar.gz` for each (a `zip` for windows), `sha256sums.txt`, and notes made
from the commits. The settings are in `.goreleaser.yaml`; the files are
written to `build/goreleaser`. To try it without publishing:

    goreleaser check
    goreleaser release --snapshot --clean

## The targets

    make setup     # the Go modules, and the link to the writing
    make link      # point ./posts at the folder where the writing lives
    make run       # the live site, on the address in the settings
    make audit     # what is written, and what is wrong with it
    make stats     # the same table, with the numbers only
    make export    # the static site, into the folder in the settings
    make verify    # what is wrong with the writing, and stop on an error
    make lint      # repair the format, then report what is left
    make check     # the format and the vet; changes no file
    make test      # the tests
    make cover     # the tests, and what they cover
    make build     # the program, for the work in progress
    make release   # the finished program, with the version in it
    make releases  # the finished program, for every system
    make bundle    # one file with the program and the writing inside it
    make install   # the finished program, into ~/.local/bin
    make smoke     # the finished program, out of the repository, doing its work
    make clean     # the compiled programs

`make help` prints the same list, with one line about each.

## The settings

`baumkuchen.yml`, at the top of the tree. Every setting has a working default,
so the file can be short, or missing altogether.

    title: Four Depths     # the tab, and the wordmark
    lang: en               # BCP 47 language tag for every page (default en)
    author: "Ada Lee"      # plain text for every page. Empty by default, omitting the author meta tag.
    heading: Read deeper  # the homepage heading; omit to hide it
    description: "Read at your depth"
                           # the meta description of the index; a post uses its Sentence
    image: cover.jpg       # the picture in images/ for shared links
    favicon: ./my-icon.png # a local icon file; omit for favicon.svg in the posts
    posts: posts           # where the markdown is read from
    dist:  dist            # where the built site is written
    url: https://example.com  # the public address without the folder
    base:  /baumkuchen     # the folder it is published in; empty for the root
    links: bare            # bare (/post/x) or slash (/post/x/)
    robots: allow          # allow or block all crawlers
    ai_training:           # allow or block AI training, or leave empty
    llms: false            # write a Markdown index for AI tools
    addr:  127.0.0.1:8080  # where the server listens

Leave `url` empty (the default) to skip tags and files that need absolute
addresses. Set it to an HTTP or HTTPS origin with no user details, path,
query or fragment. A final slash is optional. Put the folder in `base`.
Both `build` and `serve` take `--url`, for example `build --url https://example.com`.

A flag beats the file, and only a flag you actually gave:

    go run . serve --addr :3000            # this once, on another port
    go run . build --title "Something Else"
    go run . serve --heading "Read deeper" --favicon ./my-icon.png
    go run . --config other.yml

### Sharing a page

Every page has `og:title` (the page title alone), `og:description` (the
same text as the meta description), `og:site_name` and `twitter:card`.
The card is `summary` unless the page has a share picture.

Set `url` and put `image: cover.jpg` in `baumkuchen.yml` to share
`images/cover.jpg` with a link to the site. A good size is 1200 x 630 pixels.
Use a file name relative to `images/`. PNG, JPEG, GIF and WebP work.
The program refuses pictures on other hosts.

A post can choose its own picture with a line such as `image: lake.jpg`
in the front matter. Without that line, the program takes the first local
picture it can share in the post, skipping SVGs. If it finds none, it uses
the site picture. `baumkuchen check` reports a missing file or an SVG
named on an `image:` line.

With a picture and a `url`, the card is `summary_large_image` and
`og:image` gives the full address, including `base`. The picture’s alt text
goes in `og:image:alt` when present. The build adds the width and height
when it can read them from the file it wrote.

Posts have `og:type` set to `article`, with `article:tag` when tagged and
`article:published_time` for a readable `date:` in the front matter
(`YYYY-MM-DD`). The file time is never shared. The index, tag pages,
pinned pages and the 404 page have type `website` and no article tags.

With `url` set, the canonical link and `og:url` give the same published
address on every page except the 404 page. With `url: https://example.com`,
`base: /blog` and `links: slash`, both the local server and the build give
`https://example.com/blog/post/x/` for every depth of the post.

With `url` set, the index and posts include [schema.org](https://schema.org/)
data in JSON-LD. Set `author` to name the author of the posts.

### Where the settings come from

The first one that is there wins, and the order is this:

1. the file named with `--config FILE`
2. the `baumkuchen.yml` in the folder named on the command line
3. the `baumkuchen.yml` inside a program that carries one
4. the `baumkuchen.yml` in the working folder
5. the defaults in the code

The settings inside the program come before the file in the working folder: a
bundle is the same site in every folder, and a file in the folder the program
happens to run in would make it a different site in each one. `--config FILE`
comes first of all, so a writer can replace the settings of a bundle on
purpose.

Put `favicon.svg` beside your Markdown posts to set the browser icon. To use a
different SVG, PNG, or ICO file, pass `--favicon PATH` or set `favicon: PATH` in
`baumkuchen.yml`. A path in the settings file starts in the folder the
settings file is in, so the settings file and the picture travel together and
the file works wherever it is kept. A path on the command line starts in the
working directory, which is where the command line was written. The
server and static export both use the same icon. If no icon is set and the
posts folder has no `favicon.svg`, the built-in half-circle icon remains.

A key that is not a setting stops the run and names itself, because a typo
that is swallowed is a setting that quietly does nothing. The Makefile reads
the folders out of the same file, so there is one place to change them.

The settings file is looked for in this order: the one named with `--config`,
then the one in the folder named on the command line, then the one inside a
program that carries its writing, then the one in the working folder, and
last the defaults in the code. A file that is named and is not there is a
mistake, and is reported as one. A file that is not named and is not there is
not a mistake at all: the defaults stand.

A folder named on the command line that holds a `baumkuchen.yml` of its own
is read through that file: the `posts:` line in it says where the writing is,
and that is where the writing is read from. A folder named on the command
line that holds no settings file of its own is the writing itself.

The settings of the site the program was built from are not read out of the
program. A copy of it serves the site it is told about, and a build from a
folder that holds no settings file is published at the root: the links it
writes carry no folder. A bundle is the one exception, and it is made on
purpose: the settings that were in effect travel inside it.

## Where the writing lives

Every folder under the writing folder is read, however deep. The folders are
for you, not for the site: the file name is still the URL, so
`~/blog/2026/why-rivers.md` answers at `/post/why-rivers`.

In this repository the writing is a link to a folder outside it. The link is
per machine: `make setup` asks where the writing lives and makes it, or
`scripts/link-posts.sh ~/blog` makes it without a question. The link is
followed every time the writing is read, so every path inside is a real one,
and a link that is moved is followed where it now points. A program that was
copied somewhere else reads the same writing from the folder you name on the
command line.

Two folders are stepped over: `images/`, which holds the pictures, and anything
whose name starts with a dot.

**A folder whose name starts with `_` holds its files back.** Everything under
`_drafts/` is a draft, whatever its own front matter says — the folder is you
saying "not yet". Such a file is on the index and readable while the server
runs on the loopback address, marked as a draft, and never in the built site.

Two files with the same name in different folders would answer at one URL. The
first one in the walk keeps it, and the startup log names both, so the clash is
never silent.

## The publishing rule

A file in the writing folder becomes a post when it holds **one or more** of
the five depth headings. A file with none of them stays invisible: it is not
on the index, and its URL gives a 404. Nothing else controls publication.

A post keeps the order below, whichever depths it carries. It can stop early,
or skip a depth in the middle. With one depth only, the page shows no slider.

```markdown
---
date: 2026-08-14
tag: materials
---

# The Title

# Sentence
# Paragraph
# Short
# Medium
# Long
```

### The five depths

Every heading of one `#` is a marker. The **first** one is the title of the
post; each one after it names a depth. A heading of `##` or deeper is ordinary
text inside the depth it sits in.

| Heading | Depth | The length it holds |
|---|---|---|
| `# Sentence` | Sentence | One sentence. **35 words** at most. |
| `# Paragraph` | Paragraph | One paragraph, under **120 words**. |
| `# Short` | Short | About three paragraphs. |
| `# Medium` | Medium | About one page. |
| `# Long` | Long | About three pages. |

The slider follows that order, top to bottom. The `Depth` column is the name
the reader sees above the slider.

* Each depth is a whole version of the same topic at that length, not a
  continuation of the one above it. A reader can arrive at any depth first.
* Keep it brief. The `Sentence` depth stays at or under **35 words**, and a
  paragraph runs under **120 words** — at most one paragraph in four may go over.
  `parse_test.go` holds the real writing to both, where the writing is there
  to be read.
* Use the markdown: bold and italics for terms, `##` inside a long depth,
  bold run-in heads inside a medium one, lists, tables, code fences, images.
* The first `# ` line is the title. The file name is the URL.
* The index shows the `Sentence` depth, or the shortest depth a post has.
* Pictures go in `images/` beside the writing and are written as
  `![alt](/media/name.jpg)`. A line of `*italic*` under the picture becomes
  its caption. No build is needed to see them: the folder is served from disk.
* End the path with `#left`, `#right` or `#center` to place a picture:
  `![alt](/media/name.jpg#right)`. `#left` and `#right` float it and the text
  wraps beside it; `#center` sits it in the middle with no wrap. All three are
  held to **half the article width**, and the caption travels with the picture.
  A path with no modifier runs the full width. Below 620px every modifier falls
  back to full width.
* Text set in the middle of the column, two ways. A marker at the head of a
  line, the way `>` marks a quotation, for a line or two:

      -> **one line** in the middle
      -> and the next one with it

      an ordinary paragraph, which needs no closing marker

  And a fence, when a whole group of blocks belongs in the middle:

      ::: center
      ## A heading, a picture and a list
      ![alt](/media/frame.jpg)
      - and a list with them
      :::

  Both keep ordinary markdown inside them, so a link is still a link. Neither
  marker is a word, so they do not count against the 35 and the 120. An arrow
  run ends at the first line without an arrow; a fence left open at the end of
  a depth is closed for you; and inside a code fence both are only text.

  Plain HTML works as well, and is what other markdown tools understand:
  `<div align="center">`, a blank line, the markdown, a blank line, `</div>`.
* Fenced code blocks work, and are shown as one piece.
* The front matter is optional. Without a `date`, the file time is used.
* Headings are matched without case or punctuation, so `# short` and
  `# Short` are the same. `sentance` is accepted for `Sentence`. The older,
  longer names (`One sentence`, `Three paragraphs`, `One page`, `Three pages`)
  no longer work, and neither does `##` as a depth marker.
* Everything below a heading is normal markdown.

The reader's depth is kept between posts, in `localStorage` under `depth`. A
post that does not carry the chosen depth opens at the nearest one it has,
and leaves the choice alone; only moving the slider sets a new one.

The server rereads the writing when a file changes, and tells an open browser
about it, so that an edited post refreshes the page by itself. That is always
on: the server watches the writing, with `--dev` or without it.

Give `--dev` and it also reads the templates and the stylesheet from disk, and
tells an open browser when they change: a template edit refreshes the browser
and a stylesheet edit appears without a page refresh. `--dev` shows every
error in full too. Without it, the templates and the stylesheet come from
inside the program, and the build uses those too. The program does not guess:
a folder that happens to hold a `templates` folder is not a reason to read
from disk.

## draft and pinned

Three front matter properties change where a file goes.

    ---
    date: 2026-08-14
    tag: materials
    draft: true
    pinned: true
    # Lowest number first
    order: 1
    color: emerald
    depth: short
    ---

`true`, `yes`, `on` and `1` all mean yes, in any case. Anything else means no.

**draft** — the post is on the index and at its own URL while the server is
up, with a **draft** mark beside it, so you read it as a reader would. The
build leaves it out: no page, and no line on the index. The server shows the
drafts only while it answers the loopback address, where only this machine can
reach it. On any other address they are held back and their addresses give a
404, so a site on the network shows only what is finished. `--drafts` and
`--no-drafts` say which way it goes, either way.

**pinned** — the page sits above every post on the index, whatever its date,
and it drops the furniture of a post: no tag, no date, no depth count. It shows
the title and the reading time only, and its own page carries no meta line. It
keeps the depth slider if it holds more than one depth. By default the newest
pinned page comes first.

**order** — give a pinned page a whole number to set its place. The lowest
number comes first. Zero and negative numbers count. Pages with the same
number go newest first, followed by pages without a number, also newest
first. A blank `order:` leaves the page without a number. If the value
cannot be read as an integer, the program ignores it and `baumkuchen check`
warns about it. Posts ignore `order` without a warning and always sort by
`date`, newest first.

For example, set `pinned: true` in both `about.md` and `colophon.md`. Give
`about.md` `order: 1` and `colophon.md` `order: 2`. About comes first even
if Colophon is newer.

The pinned pages stand in a row across the top of the index, with no label over
them, and the posts follow with no label either. The row wraps onto the next
line when the window is too narrow to hold it, so the pages keep their order on
a phone.

## color

A post may take its own accent with `color:` in the front matter. It changes
the tag, the depth label, the slider, a link in the prose, and every hover on
that page. The index and the other posts keep the site's own accent.

    ---
    color: emerald
    ---

The names are the ones Tailwind uses, because they are easy to remember:

`slate` · `gray` · `zinc` · `neutral` · `stone` · `red` · `orange` · `amber` · `yellow` · `lime` · `green` · `emerald` · `teal` · `cyan` · `sky` · `blue` · `indigo` · `violet` · `purple` · `fuchsia` · `pink` · `rose`

The values are not Tailwind's. Each one was found by walking the lightness of
its hue until it reads at about **5.6:1** on the paper and **8.4:1** on the
dark ground, which is where the site's own accent sits. An accent is a link
colour here, so it has to be readable, not only visible. Every name carries
two values, one for each ground, and the theme picks.

A name that is not on the list is dropped: the page keeps the site's accent,
and `make audit` reports the line. To change a value, or to add a name, the
whole palette is the block under `the named colours` in `static/style.css`.

## The typefaces

Two families, and both are inside the program, in `static/fonts/`. The page
asks no other host for a font, so the site reads the same with no network, and
no reader is reported to a font service.

If you change a face in `static/style.css`, the `?v=<hash>` of the font file
is added to its `url(...)` for you, in the served and the built stylesheet.
Keep the url relative: `url(fonts/<file>)`.

* **Literata** sets the writing. It was drawn for reading books on a screen: a
  tall lower case, an even colour, and figures that cannot be taken for
  letters.
* **Jost** sets the titles and the chrome. It is a geometric sans in the line
  of the German 1920s, the years that argued for writing in lower case only,
  which is how this whole site is set.

Both are under the SIL Open Font License, and each licence travels beside its
font. To change a face, put the new `woff2` in `static/fonts/`, name it in the
`@font-face` block at the top of `static/style.css`, and set `--serif` or
`--sans` under it. The files hold the Latin letters only; a letter they do not
hold falls back to the reader's own fonts.

## depth

A post may open at a depth of its own with `depth:` in the front matter. It
takes the same five names the headings take.

    ---
    depth: short
    ---

Three things can say which depth a post opens at, and they rank:

1. **the address** — `#medium` in a link the reader followed
2. **the post** — this `depth:` line
3. **the reader** — the depth they last chose, kept in `localStorage`

So a post that is worth meeting at its Short version says so, and that beats
the reader's standing choice; but a link someone sent them still wins, because
that link was made on purpose. Moving the slider still writes the reader's
choice, so the next post they open follows them again.

A name that is not one of the five is dropped, and the post opens the way every
other post does. `make audit` reports that, and also a `depth:` naming a depth
the post does not carry — the post still opens at the nearest one it has.

## The build of the site

    make export             # into ./dist, from the folder in the settings
    make export DIST=out    # somewhere else, from where you stand
    make export CONFIG=sites/demo/baumkuchen.yml    # into the folder that file names
    ./build/baumkuchen build ~/blog -o out    # from any folder

It writes the URLs the server already answers on, so nothing changes when you
deploy:

    dist/index.html
    dist/post/<slug>/index.html
    dist/404.html
    dist/robots.txt
    dist/static/style.css   app.js
    dist/static/fonts/*
    dist/media/*
    dist/.baumkuchen-build   the list of the files the build wrote

The built site asks for its own files (stylesheet, script, fonts, favicon)
with `?v=<hash>`: the first 8 hex characters of the SHA-256 of the file, for
example `/static/style.css?v=3f9a1c2b`. A CDN that keeps a file for a fixed
time (the cache of DigitalOcean App Platform cannot be turned off) can then
never give a new page an old file. A query string was chosen over hashed file
names so the file names, the `static/` folder and the build list stay as they
are. If a CDN ignores query strings, the fallback is hashed file names
(`style.3f9a1c2b.css`); that would be a new decision, made in
`internal/blog/assets.go`. Pictures in `/media/` keep their addresses.

A draft never reaches it, and neither does a file with no depth, unless
`--drafts` is given. `make export` clears the folder of the last build first,
so a post you renamed leaves no page behind; the clearing is done by `--clean`,
which removes the files the last build wrote — the build leaves their names in
`.baumkuchen-build` — and the folders those files leave empty, and nothing
else: a file of your own in the folder stays. A folder that holds files but
no `.baumkuchen-build` is not a build, so it is refused and nothing is
removed.

The list stays behind after the clean, and is empty then: the folder is still
a build, and it holds nothing of the build's now. A second clean finds
nothing to remove and does not fail, so a build that fails between the clean
and the write can be cleaned again.

`--no-manifest` leaves no `.baumkuchen-build` in the folder: the build removes
it at the end. Use it only for a folder that is made new for each build, such
as the folder of a host's build. `--clean --no-manifest` cleans from the list
of an earlier build (or does nothing on a missing or empty folder), writes the
site, and removes the list. A later `--clean` on that folder is refused,
because it holds files but no `.baumkuchen-build`, and nothing says which
files are the build's.

The finished program does the same build, without the repository:

    ./build/baumkuchen build ~/blog -o out

The built site is not kept in the repository. It is what a run makes, and the
repository holds the program that makes it.

### The folder the site is published in

Every link the site writes starts at the root, because that is where the server
answers. A GitHub **project page** is served from a folder — this one is at
`/baumkuchen/` — so the build puts that folder in front of each link. The
setting is one line in `baumkuchen.yml`:

    base: /baumkuchen

A flag beats the file:

    ./build/baumkuchen build ~/blog --base /blog -o out

Leave `base` empty for a custom domain or a user site, both of which are
served from the root. The build adds the folder to addresses that start
with a single `/` in `href`, `src`, `poster`, `data-src` and each candidate in
`srcset`. It leaves relative addresses, addresses with a scheme and those
that start with `//` alone. The running server ignores `base` and always
answers at the root.

### Links with a slash

A build writes each page as `post/<slug>/index.html`, and links to it as
`/post/<slug>`. A host has to map that to the folder. GitHub Pages does;
a host that does not (DigitalOcean App Platform, the Spaces CDN, any host that
does not map `/x` to `/x/index.html`) needs the slash:

    links: slash

or `build --links slash`. With `bare` (the default) the links are
`/post/<slug>` and `/tag/<tag>`; with `slash` they are `/post/<slug>/` and
`/tag/<tag>/`, in the cards, the tag links, the pinned pages, the links
between posts and `404.html`. `base` still applies (`/blog/post/<slug>/`).
Any other value stops the build. `serve` answers both forms.

### Crawlers

The server answers at `/robots.txt` and the build writes the same file.
By default, `robots: allow` lets all crawlers visit. To ask them to stay
away, set `robots: block` in `baumkuchen.yml` or use `build --robots block`
for one build. Only `allow` and `block` are accepted.

To let search engines visit but ask crawlers to leave your writing out of
AI training, set `ai_training: block` in `baumkuchen.yml`. This adds
`Content-Usage: train-ai=n` after `Allow: /`. With `ai_training: allow`,
the line reads `Content-Usage: train-ai=y`. Leave the setting empty or
omit it to state no preference. With `robots: block`, the program writes
no `Content-Usage` line.

`Content-Usage` comes from an [IETF draft](https://datatracker.ietf.org/doc/draft-ietf-aipref-attach/).
It is not yet a standard. A crawler can ignore the request.

With `url` set and crawlers allowed, the build and the server also give
`sitemap.xml`. Its address is the last line of `robots.txt`. It lists the
index, published posts (including pinned pages) and their tag pages.
Drafts stay out even with `--drafts`. Only a readable date in a post's
front matter gives it a `lastmod`. The build stops above 50,000 addresses.
Without `url` or with `robots: block`, the program skips the sitemap.

If the site is in a folder (`base` is set), its `robots.txt` is not at
the root of the host, so crawlers never read its `Sitemap:` line. Submit
the sitemap address to the search engine by hand, for example
`https://example.org/baumkuchen/sitemap.xml`.

Crawlers look for `robots.txt` only at the root of the host. On a GitHub
project page at `/baumkuchen/`, they miss `/baumkuchen/robots.txt`. So
`block` also puts `<meta name="robots" content="noindex, nofollow">` on
every page. With `allow`, only draft pages and the 404 page carry that tag.

`robots.txt` is a request, not a lock. Anyone can still read the pages.

### A Markdown index for AI tools

For the guide to running the program, use [`baumkuchen llm`](#the-commands).

Set `llms: true` to build and serve [`/llms.txt`](https://llmstxt.org/).
It is off by default. When enabled, it needs `url` or `--url` for absolute
links. Without one, the build or server stops with an error.

The file lists pinned pages and posts in index order, with the Sentence
from each. Drafts stay out even with `--drafts`. Setting `llms: false` or
`robots: block` turns the file off. The next build removes the old file
if the build manifest lists it.

## Publishing

The test blog in `test-blog/` is published by itself. A push to `master` that
touches the program, the templates, the stylesheet, the settings or the test
blog builds it with this program and puts it on GitHub Pages:

    https://wusher.github.io/baumkuchen/

The workflow is `.github/workflows/pages.yml`. It builds the test blog under the
name `baumkuchen` (`--title`, so the title in the settings file is untouched),
checks that the pages are the test blog, that the title, the wordmark and the
footer carry that name, and that every link carries the folder the
site is published in, and then publishes the result. Nothing is done by hand,
and no password is kept in the repository.

## Deploy on DigitalOcean App Platform

A site can be built by App Platform from its own repository, with
`go tool baumkuchen`. The repository holds:

    baumkuchen.yml     the settings
    posts/             the writing (the folder the settings name)
    go.mod, go.sum

Make the module once, with Go 1.24 or newer:

    go mod init example.com/site
    go get -tool github.com/wusher/baumkuchen@v0.0.1

`go.mod` then holds the line `tool github.com/wusher/baumkuchen` and a
`require` line. Commit `go.mod` and `go.sum`, so the Go buildpack is detected.
Do not put a `Dockerfile` in the repository root: it takes precedence over the
static site build.

The app is a static site:

- build command: `go tool baumkuchen build --config baumkuchen.yml --out dist --clean --no-manifest --links slash`
- output folder: `dist`
- error document: `404.html`
- `base:` in `baumkuchen.yml`: empty. A custom domain and the default
  `*.ondigitalocean.app` domain are both served from the root.
- links: the build command has `--links slash` (or set `links: slash` in
  `baumkuchen.yml`, next to the empty `base:` line). App Platform may not map
  `/post/<slug>` to `/post/<slug>/index.html`, and then bare links answer 404.
  Slash is the safe choice. See "Links with a slash".

The app spec:

    name: my-blog
    static_sites:
      - name: site
        github: {repo: you/my-blog, branch: main, deploy_on_push: true}
        environment_slug: go
        build_command: go tool baumkuchen build --config baumkuchen.yml --out dist --clean --no-manifest --links slash
        output_dir: dist
        error_document: 404.html

Put it in the "App Spec" editor of the control panel, or give it to
`doctl apps create --spec app.yaml`.

To update the program, run `go get -tool github.com/wusher/baumkuchen@vX.Y.Z`
and commit `go.mod` and `go.sum`.

## Moving between the depths

Four ways, all the same move:

* the **slider**, dragged or clicked anywhere along it
* the **‹ and ›** buttons on either side of it, one depth at a time
* the **left and right arrow keys**, from anywhere on the page
* a **link** that ends in a depth name

Up, down, home and end work as well, but only while the slider itself has the
focus: those keys scroll the page, and taking them from a reader who is only
reading would be rude. The arrows are safe to take, because nothing on the
page scrolls sideways. Typing in a field is never interrupted.

## A link to a depth

The address carries the depth: `/post/why-rivers-meander#medium`. The five
names are the ones in the markdown — `#sentence`, `#paragraph`, `#short`,
`#medium`, `#long`.

Moving the slider writes the name into the address with `replaceState`, so the
page does not jump and the back button leaves the post instead of stepping
through every depth. A copied link opens at that depth; a post that does not
carry it opens at the nearest one it has. The address beats the depth kept in
`localStorage`. A hash that is not one of the five is left to the browser, so a
footnote link still works.

Only the depth on screen is in the page for a reader view or a clipper: the
others carry `aria-hidden` and `inert`, which is what those tools read. A
clipping holds one depth, not five.

## The setup

`baumkuchen doctor [folder]` shows which settings and posts the program found,
which values came from defaults, and how many posts are published or held back.
It checks the pictures, shows the public address and generated files, and says
where a build goes and whether the server shows drafts. It reads local files
without writing anything or using the network. Use `--json` for the same items
and totals as JSON (schema 1).

An item marked `ok` passed. An optional feature can be `off`. A `warning`
points out something worth checking. An `error` means the setup needs fixing.
The report continues after an error and marks dependent checks `skip`.
The command exits with 1 for any error, 0 otherwise, or 2 for a bad command
line. Run `baumkuchen check` for the writing itself.

## The check

`baumkuchen check` says what is wrong with the writing, and how much of it is
right. It is the same report as text and as JSON.

    baumkuchen check ~/blog              # the report, as text
    baumkuchen check --json ~/blog       # the same report, as JSON
    baumkuchen check --strict ~/blog     # stop with 1 on a warning as well
    make verify                          # the same, on the writing in the settings

The text report holds the counts of the site and then every finding:

    12 published post(s), 1 draft(s), 0 without a depth
    warning: no depth for: Paragraph, Short, Medium, Long
    0 error(s), 1 warning(s)

The JSON holds the same counts and the same findings, so a script can read
them:

    $ baumkuchen check --json ~/blog | jq .published
    12

It says which shape it is before anything else: the `schema` field is the
first one, and it is `1` now. A script can read it first, and know what it is
looking at.

    {
      "schema": 1,
      "published": 12,
      "drafts": 1,
      "incomplete": 0,
      "warnings": 1,
      "errors": 0,
      "findings": [
        {
          "level": "warning",
          "kind": "missing-depths",
          "slug": "why-rivers",
          "file": "why-rivers.md",
          "message": "no depth for: Paragraph, Short, Medium, Long"
        }
      ]
    }

The fields of the report:

* `schema` — the shape of the report: `1` now
* `published` — the posts that carry a depth and are not drafts
* `drafts` — the posts held back
* `incomplete` — the files that carry no depth at all
* `warnings` — the findings that are warnings
* `errors` — the findings that are errors
* `findings` — every finding, in the order they were found

Every finding holds:

* `level` — `error` or `warning`
* `kind` — what it is about, so a script can pick it out. The kinds are
  `missing-depths` (a post that does not carry every depth), `bad-date` (a
  date that cannot be read), `bad-order` (a warning when a pinned page has
  a nonblank `order` that is not a whole number),
  `duplicate-depth` (a depth written under more
  than one heading: both sections show, joined in file order), `duplicate-slug` (two files that want the same
  address), `missing-picture` (a picture that is missing) and `bad-image`
  (an invalid name or format on an `image:` line)
* `slug` — the post it is about, when it is about one
* `file` — the file it is about, when it is about one
* `message` — what is wrong, in a sentence

It leaves with 1 when the writing holds an error, and 0 when it does not. With
`--strict` a warning is an error as well. The report goes to the standard
output and the log to the standard error, so a pipe gets the report and
nothing else.

A picture is looked for under `/media/`, in the images folder beside the
posts. The name in the address is the name of the file: a query is left out,
and the escapes of a URL are read back, so `/media/my%20pic.png` is looked for
under `my pic.png`. A picture on another host is not looked for at all: it is
not ours, and it is not in the folder. One picture is reported once for a
post, however many depths point at it.

## The audit

`scripts/audit.sh` gives one row per file — the words in each of the five
depths, the total written, and the time to read the longest depth — and under
a row, whatever is wrong with that file.

    make audit                  # the table and the findings
    make stats                  # the table alone
    scripts/audit.sh --words    # the most words first
    scripts/audit.sh posts/a.md # one file

The **title carries the verdict**: plain when the file is clean, amber when it
holds a warning, red when it holds an error. It reports:

* the depth headings a file does not carry, and a heading with nothing under it
* **a heading of one `#` that names no depth.** The site matches every `#`
  after the title against the five names; one that matches nothing takes its
  text with it, and those words never reach the page. This is an error.
* a missing title, or a missing `date` or `tag`
* a `Sentence` depth above 35 words, or a `Paragraph` depth at 120 or more
* a picture the file points at that is not in `images/`
* a word written twice in a row, where the two words touch

Rows come in the order of the index: pinned first, then the newest. A depth
that is not written shows a dot. The state — ` draft`, ` pinned` — sits at
the end of the row on purpose: a mark from a nerd font may take two columns
while it counts as one character, so nothing that can change width is put to
the left of a number. Every cell is padded by character, not by byte, because
`printf` counts bytes and a dot is two of them.

It counts the way the site counts: a picture and its caption are not prose, and
a code fence does count. It ends with 1 if any file holds an error, and 0 for
warnings only, so it fits in a hook or a pipeline. A missing depth is a
warning, because a post may stop early by design, and a `draft: true` file may
hold nothing at all.

The report is coloured, and a pipe turns the colour off. Two switches change
that:

    AUDIT_COLOR=always|never   force the colour on or off
    AUDIT_ICONS=0              plain marks, for a terminal with no nerd font

## The scripts

    scripts/audit.sh         # what is written, and what is wrong with it
    scripts/link-posts.sh    # point ./posts at the folder where the writing lives
    scripts/smoke.sh         # the finished program, out of the repository

Use `baumkuchen new PATH` to start a draft from the command line with a file
name of your choice.

`audit.sh` is the audit above, and the section **The audit** says what it
reports and how it counts.

## The files

    main.go     the program: the embedded templates, the stylesheet, the exit codes
    cli.go      the command line: the commands, the flags, the help
    commands.go what each command does
    settings.go where the settings come from, and what they are
    internal/blog/  the site: the posts, the pages, the build, the server
    internal/content/  where the writing comes from: a folder, or files in the program
    internal/bundle/   putting the writing inside a copy of the program
    templates/  layout, index, post, 404
    static/     one stylesheet, one script, two typefaces
    scripts/    the audit, the link, the smoke test
    docs/       the screenshots in this README
    test-blog/  a second set of writing, made for the test
    posts/      a link to the writing, which lives outside this repository
    baumkuchen.yml  the settings
    Makefile    the targets above
    .goreleaser.yaml  the release: the archives and the checksums
    .github/workflows/  the checks on every push, the publishing, and release.yml

The tests run on writing made for them. The one test that reads the real
posts skips when they are not there, and runs when `BAUMKUCHEN_POSTS` names
them.

`test-blog/` holds ten articles about basic science, each written at all five
depths and each with its own pictures, and three pages — `about.md`,
`how-to-read.md` and `colophon.md` — which are pinned, so they stand in a row
at the top of the index. `test-blog/NOTES.txt` says more about the folder.
They are read like any other folder of writing:

    ./build/baumkuchen serve test-blog --addr 127.0.0.1:8080
    POSTS=test-blog IMAGES=test-blog/images scripts/audit.sh

## The checks

    make check   # the format and the vet; changes no file
    make test    # the tests
    make cover   # the tests, and what they cover
    make lint    # repair the format, then report what is left
    make verify  # what is wrong with the writing, and stop on an error
    make smoke   # the finished program, out of the repository, doing its work

The same checks run on every push, in `.github/workflows/ci.yml`. The smoke
test is the one that proves the program stands on its own: it builds the site
in a working folder that holds nothing else, serves it, changes a post and
sees the change, shows a draft on the loopback address and holds it back on
another, reads the count of the posts with `jq`, and does the same with a copy
that has the writing inside it.
