module Kit.LinkifyTest exposing (suite)

import Expect
import Json.Decode as Decode
import Kit.Linkify as Linkify exposing (Segment(..))
import Kit.PathCases as PathCases
import Test exposing (Test, describe, test)


suite : Test
suite =
    describe "Linkify.split"
        [ describe "finding ids"
            (List.map splits
                [ ( "an id in a sentence", ( [ "sh", "bl" ], "Does sh-12 need the flag" ), [ Plain "Does ", BeadId "sh-12", Plain " need the flag" ] )
                , ( "an id of another known prefix with a dotted tail", ( [ "sh", "bl" ], "from bl-3.1 here" ), [ Plain "from ", BeadId "bl-3.1", Plain " here" ] )
                , ( "a text that is only an id", ( [ "sh" ], "sh-12" ), [ BeadId "sh-12" ] )
                , ( "two ids side by side", ( [ "sh", "bl" ], "sh-12 bl-3.1" ), [ BeadId "sh-12", Plain " ", BeadId "bl-3.1" ] )
                , ( "the same id twice", ( [ "sh" ], "sh-1 and sh-1" ), [ BeadId "sh-1", Plain " and ", BeadId "sh-1" ] )
                , ( "letters in the id", ( [ "sh" ], "see sh-abc now" ), [ Plain "see ", BeadId "sh-abc", Plain " now" ] )
                , ( "letters and digits mixed in the id", ( [ "sh" ], "see sh-a1b2 now" ), [ Plain "see ", BeadId "sh-a1b2", Plain " now" ] )
                , ( "digits then letters", ( [ "sh" ], "see sh-12a now" ), [ Plain "see ", BeadId "sh-12a", Plain " now" ] )
                , ( "several dotted parts", ( [ "sh" ], "sh-1.2.3 done" ), [ BeadId "sh-1.2.3", Plain " done" ] )
                , ( "a prefix of a project with a hyphenated tail like dk-5lb.22", ( [ "dk" ], "story dk-5lb.22 next" ), [ Plain "story ", BeadId "dk-5lb.22", Plain " next" ] )
                , ( "the longer of two prefixes that end alike", ( [ "sh", "ssh" ], "ssh-1 and sh-2" ), [ BeadId "ssh-1", Plain " and ", BeadId "sh-2" ] )
                , ( "an id at the start of a second line", ( [ "sh" ], "first\nsh-12\nlast" ), [ Plain "first\n", BeadId "sh-12", Plain "\nlast" ] )
                ]
            )
        , describe "bounds"
            (List.map splits
                [ ( "a trailing dot after the id stays outside", ( [ "bl" ], "bl-3.1." ), [ BeadId "bl-3.1", Plain "." ] )
                , ( "a trailing dot at the end of a sentence stays outside", ( [ "sh" ], "Is it sh-12. Yes" ), [ Plain "Is it ", BeadId "sh-12", Plain ". Yes" ] )
                , ( "a comma ends it", ( [ "sh" ], "sh-12, then" ), [ BeadId "sh-12", Plain ", then" ] )
                , ( "a question mark ends it", ( [ "sh" ], "is it sh-12?" ), [ Plain "is it ", BeadId "sh-12", Plain "?" ] )
                , ( "a colon ends it", ( [ "sh" ], "sh-12: done" ), [ BeadId "sh-12", Plain ": done" ] )
                , ( "parentheses bound it", ( [ "sh" ], "(sh-12)" ), [ Plain "(", BeadId "sh-12", Plain ")" ] )
                , ( "quotes bound it", ( [ "sh" ], "\"sh-12\"" ), [ Plain "\"", BeadId "sh-12", Plain "\"" ] )
                , ( "an underscore is not part of an id", ( [ "sh" ], "_sh-12_" ), [ Plain "_", BeadId "sh-12", Plain "_" ] )
                , ( "a dot followed by a letter is not part of the tail", ( [ "sh" ], "sh-12.a" ), [ BeadId "sh-12", Plain ".a" ] )
                , ( "a second dot with no digit after it is not part of the tail", ( [ "sh" ], "sh-12..3" ), [ BeadId "sh-12", Plain "..3" ] )
                ]
            )
        , describe "plain text"
            (List.map splits
                [ ( "no text", ( [ "sh" ], "" ), [] )
                , ( "no known prefixes", ( [], "sh-12" ), [ Plain "sh-12" ] )
                , ( "an unknown prefix", ( [ "sh", "bl" ], "does x-12 cover it" ), [ Plain "does x-12 cover it" ] )
                , ( "a known prefix glued to letters before it", ( [ "sh" ], "xsh-12" ), [ Plain "xsh-12" ] )
                , ( "a known prefix glued to a digit before it", ( [ "sh" ], "1sh-12" ), [ Plain "1sh-12" ] )
                , ( "a known prefix after a hyphen", ( [ "sh" ], "x-sh-12" ), [ Plain "x-sh-12" ] )
                , ( "an id followed by a hyphen and more", ( [ "sh" ], "sh-12-a" ), [ Plain "sh-12-a" ] )
                , ( "an id followed by a bare hyphen", ( [ "sh" ], "sh-12-" ), [ Plain "sh-12-" ] )
                , ( "a prefix and hyphen with nothing after", ( [ "sh" ], "sh-" ), [ Plain "sh-" ] )
                , ( "a prefix and hyphen then a space", ( [ "sh" ], "sh- 12" ), [ Plain "sh- 12" ] )
                , ( "a prefix and hyphen then a dot", ( [ "sh" ], "sh-.1" ), [ Plain "sh-.1" ] )
                , ( "the prefix alone", ( [ "sh" ], "the sh team" ), [ Plain "the sh team" ] )
                , ( "a prefix without its hyphen", ( [ "sh" ], "sh12" ), [ Plain "sh12" ] )
                ]
            )
        , test "an unknown id beside a known one leaves only the known one a link" <|
            \_ ->
                Linkify.split "" [ "sh", "bl" ] "Does sh-12 need the flag from bl-3.1, or does x-12 cover it?"
                    |> Expect.equal
                        [ Plain "Does "
                        , BeadId "sh-12"
                        , Plain " need the flag from "
                        , BeadId "bl-3.1"
                        , Plain ", or does x-12 cover it?"
                        ]
        , filePaths
        , sharedPathCases
        ]


filePaths : Test
filePaths =
    describe "file paths"
        [ describe "a path with a slash and an extension links"
            (List.map pathSplits
                [ ( "a relative path with a full stop after it", "see web/cart.go.", [ Plain "see ", file "web/cart.go" "web/cart.go" Nothing, Plain "." ] )
                , ( "an extension of a letter and a digit", "a/b.x1", [ file "a/b.x1" "a/b.x1" Nothing ] )
                , ( "several full stops after the path stay outside", "web/cart.go...", [ file "web/cart.go" "web/cart.go" Nothing, Plain "..." ] )
                , ( "one full stop after the path stays outside", "web/cart.go.", [ file "web/cart.go" "web/cart.go" Nothing, Plain "." ] )
                , ( "a full stop after the line stays outside", "web/cart.go:3.", [ file "web/cart.go:3" "web/cart.go" (Just 3), Plain "." ] )
                , ( "a line after the path is part of the link's text, not of its path", "web/cart.go:3 holds it", [ file "web/cart.go:3" "web/cart.go" (Just 3), Plain " holds it" ] )
                , ( "a path in backticks", "`./docs/a.md`", [ Plain "`", file "./docs/a.md" "./docs/a.md" Nothing, Plain "`" ] )
                , ( "an absolute path under the card's project", "/work/shop/docs/a.md", [ file "/work/shop/docs/a.md" "/work/shop/docs/a.md" Nothing ] )
                , ( "a path that climbs out of the project", "../secret.txt", [ file "../secret.txt" "../secret.txt" Nothing ] )
                , ( "a path in the tmp folder", "tmp/story.md", [ file "tmp/story.md" "tmp/story.md" Nothing ] )
                , ( "a bead id inside a path is part of the path, not a bead link", "docs/dk-5lb.2.md", [ file "docs/dk-5lb.2.md" "docs/dk-5lb.2.md" Nothing ] )
                , ( "hyphens and underscores belong to a path", "web/my-file_v2.go", [ file "web/my-file_v2.go" "web/my-file_v2.go" Nothing ] )
                , ( "a path after a line break", "a\nweb/cart.go", [ Plain "a\n", file "web/cart.go" "web/cart.go" Nothing ] )
                ]
            )
        , describe "a stretch that is not a path stays text"
            (List.map pathSplits
                [ ( "a file with no slash", "README.md", [ Plain "README.md" ] )
                , ( "a path with no extension", "script/test", [ Plain "script/test" ] )
                , ( "two words around a slash", "and/or", [ Plain "and/or" ] )
                , ( "numbers with a dot", "1.5 or 2.0", [ Plain "1.5 or 2.0" ] )
                , ( "a url", "https://example.com/a.js", [ Plain "https://example.com/a.js" ] )
                , ( "an absolute path outside the card's project", "/etc/hosts.conf", [ Plain "/etc/hosts.conf" ] )
                , ( "an absolute path in the scratchpad", "/tmp/claude-1000/a.md", [ Plain "/tmp/claude-1000/a.md" ] )
                , ( "an empty segment", "a//b.md", [ Plain "a//b.md" ] )
                , ( "a path ending in a slash", "web/cart/", [ Plain "web/cart/" ] )
                , ( "a last segment whose dot is followed by nothing", "web/cart.", [ Plain "web/cart." ] )
                , ( "an extension that is only a hyphen", "web/cart.-", [ Plain "web/cart.-" ] )
                , ( "an extension that starts with an underscore", "web/a._b", [ Plain "web/a._b" ] )
                , ( "an extension that starts with a hyphen", "a/b.-x", [ Plain "a/b.-x" ] )
                , ( "a path ending in a file name and a slash", "web/cart.go/", [ Plain "web/cart.go/" ] )
                , ( "a path glued to a colon before it", "see:web/cart.go", [ Plain "see:web/cart.go" ] )
                , ( "a path that starts with the project's name but not the project's folder", "/work/shopping/a.md", [ Plain "/work/shopping/a.md" ] )
                ]
            )
        , describe "the line"
            (List.map pathSplits
                [ ( "a further colon and digits are not part of the link", "web/cart.go:3:4", [ file "web/cart.go:3" "web/cart.go" (Just 3), Plain ":4" ] )
                , ( "a colon with no digits is not part of the link", "web/cart.go: done", [ file "web/cart.go" "web/cart.go" Nothing, Plain ": done" ] )
                , ( "a line of several digits", "web/cart.go:120", [ file "web/cart.go:120" "web/cart.go" (Just 120) ] )
                ]
            )
        , test "an absolute path links only under the project it is given" <|
            \_ ->
                Linkify.split "/work/other" [] "/work/shop/docs/a.md"
                    |> Expect.equal [ Plain "/work/shop/docs/a.md" ]
        , test "a bead id elsewhere in the same text still links beside a path" <|
            \_ ->
                Linkify.split "/work/shop" [ "dk" ] "see docs/dk-5lb.2.md and dk-5lb.3"
                    |> Expect.equal [ Plain "see ", file "docs/dk-5lb.2.md" "docs/dk-5lb.2.md" Nothing, Plain " and ", BeadId "dk-5lb.3" ]
        , test "a bead id before a path and the path each link" <|
            \_ ->
                Linkify.split "/work/shop" [ "dk" ] "dk-5lb.3 changed web/cart.go"
                    |> Expect.equal [ BeadId "dk-5lb.3", Plain " changed ", file "web/cart.go" "web/cart.go" Nothing ]
        ]


type alias PathCase =
    { name : String
    , project : String
    , text : String
    , paths : List String
    }


{-| The table that the Go test of internal/richtext reads too.
-}
sharedPathCases : Test
sharedPathCases =
    describe "the paths of the cases shared with docket" <|
        case Decode.decodeString (Decode.list pathCase) PathCases.json of
            Ok cases ->
                List.map linksPaths cases

            Err error ->
                [ test "the table decodes" <|
                    \_ -> Expect.fail (Decode.errorToString error)
                ]


pathCase : Decode.Decoder PathCase
pathCase =
    Decode.map4 PathCase
        (Decode.field "name" Decode.string)
        (Decode.field "project" Decode.string)
        (Decode.field "text" Decode.string)
        (Decode.field "paths" (Decode.list Decode.string))


linksPaths : PathCase -> Test
linksPaths { name, project, text, paths } =
    test name <|
        \_ -> Linkify.split project [] text |> List.filterMap pathOf |> Expect.equal paths


pathOf : Segment -> Maybe String
pathOf segment =
    case segment of
        FilePath { path } ->
            Just path

        _ ->
            Nothing


file : String -> String -> Maybe Int -> Segment
file text path line =
    FilePath { text = text, path = path, line = line }


pathSplits : ( String, String, List Segment ) -> Test
pathSplits ( name, text, want ) =
    test name <|
        \_ -> Linkify.split "/work/shop" [ "dk" ] text |> Expect.equal want


splits : ( String, ( List String, String ), List Segment ) -> Test
splits ( name, ( prefixes, text ), want ) =
    test name <|
        \_ -> Linkify.split "" prefixes text |> Expect.equal want
