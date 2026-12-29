module Kit.PathCases exposing (json)

{-| Which paths of a text are file links: one table that Kit.LinkifyTest and
the Go test of internal/richtext both read, so that the page's rule and
docket's cannot drift apart. The Go test reads the JSON out of this file, so
it holds no backslash.
-}


json : String
json =
    """
[ { "name": "a relative path", "project": "/work/shop", "text": "see web/cart.go now", "paths": [ "web/cart.go" ] }
, { "name": "a path with a line is given without it", "project": "/work/shop", "text": "web/cart.go:12 holds it", "paths": [ "web/cart.go" ] }
, { "name": "a path that ends a sentence with a full stop", "project": "/work/shop", "text": "It is in web/cart.go.", "paths": [ "web/cart.go" ] }
, { "name": "a path with a line that ends a sentence", "project": "/work/shop", "text": "See web/cart.go:3.", "paths": [ "web/cart.go" ] }
, { "name": "a path glued to a colon before it", "project": "/work/shop", "text": "see:web/cart.go", "paths": [] }
, { "name": "a path after a colon and a space", "project": "/work/shop", "text": "see: web/cart.go", "paths": [ "web/cart.go" ] }
, { "name": "a path after https:", "project": "/work/shop", "text": "https:web/cart.go", "paths": [] }
, { "name": "a url", "project": "/work/shop", "text": "https://example.com/a/b.html", "paths": [] }
, { "name": "an absolute path in the project", "project": "/work/shop", "text": "/work/shop/docs/a.md", "paths": [ "/work/shop/docs/a.md" ] }
, { "name": "an absolute path outside the project", "project": "/work/shop", "text": "/etc/hosts.txt", "paths": [] }
, { "name": "an absolute path in a folder that starts with the project's name", "project": "/work/shop", "text": "/work/shopping/a.md", "paths": [] }
, { "name": "an absolute path when there is no project", "project": "", "text": "/work/shop/docs/a.md", "paths": [] }
, { "name": "a path with an empty part", "project": "/work/shop", "text": "a//b.md", "paths": [] }
, { "name": "a path without an extension", "project": "/work/shop", "text": "run script/test", "paths": [] }
, { "name": "a bare file name", "project": "/work/shop", "text": "read notes.txt", "paths": [] }
, { "name": "an extension that starts with a digit", "project": "/work/shop", "text": "x/y.7z", "paths": [ "x/y.7z" ] }
, { "name": "an extension that starts with an underscore", "project": "/work/shop", "text": "web/a._b", "paths": [] }
, { "name": "a letter outside ASCII is no part of a path", "project": "/work/shop", "text": "web/café.go", "paths": [] }
, { "name": "a path starts after a letter outside ASCII", "project": "/work/shop", "text": "éweb/cart.go", "paths": [ "web/cart.go" ] }
, { "name": "a path ends before a letter outside ASCII", "project": "/work/shop", "text": "web/cart.goé", "paths": [ "web/cart.go" ] }
, { "name": "capitals, digits, hyphens and underscores, and a dot first", "project": "/work/shop", "text": "(./Web2/my-file_v2.GO)", "paths": [ "./Web2/my-file_v2.GO" ] }
, { "name": "a second colon and digits after the line", "project": "/work/shop", "text": "web/cart.go:3:4", "paths": [ "web/cart.go" ] }
, { "name": "several paths in order with a repeat kept", "project": "/work/shop", "text": "b/two.go, a/one.go and b/two.go:7", "paths": [ "b/two.go", "a/one.go", "b/two.go" ] }
]
"""
