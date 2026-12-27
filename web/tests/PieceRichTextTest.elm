module PieceRichTextTest exposing (suite)

import Board
import Expect
import Fixtures exposing (emptyDetail)
import Html
import Html.Attributes
import Json.Decode as Decode
import Piece exposing (Activity(..), Answer(..), Place(..))
import RichText exposing (Align(..), Block(..), Inline(..), LinkKind(..))
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (Selector, attribute, class, containing, exactText, id, tag, text)
import TestQuery exposing (dataPart)


type Msg
    = OpenedBead String
    | OpenedFile String (Maybe Int)
    | OtherMsg


suite : Test
suite =
    describe "rich text in pieces"
        [ blockSuite
        , inlineSuite
        , linkSuite
        , beadSuite
        , fileSuite
        , placeSuite
        ]


blockSuite : Test
blockSuite =
    describe "a block of the why"
        [ test "the doc is wrapped in one div with data-part rich-text" <|
            \_ ->
                cardOf (\c -> { c | whyDoc = [ offTheLine, Paragraph [ Text "hello" ] ] })
                    |> Query.findAll [ dataPart "rich-text" ]
                    |> Expect.all
                        [ Query.count (Expect.equal 1)
                        , Query.index 0 >> Query.has [ tag "div" ]
                        ]
        , describe "is drawn as its element"
            (List.map drawsAs
                [ ( "a paragraph is a p", [ Paragraph [ Text "hello" ] ], ( [ tag "p" ], [ text "hello" ] ) )
                , ( "a heading is a div of class md-heading with its level", [ Heading 3 [ Text "Title" ] ], ( [ tag "div", class "md-heading", dataLevel "3" ], [ text "Title" ] ) )
                , ( "a quote is a blockquote of its blocks", [ Quote [ Paragraph [ Text "wise" ] ] ], ( [ tag "blockquote" ], [ tag "p", text "wise" ] ) )
                , ( "a rule is an hr", [ Rule ], ( [ tag "hr" ], [ tag "hr" ] ) )
                ]
            )
        , test "a bullet list is a ul with an li for each item" <|
            \_ ->
                whyCard [ ListBlock { ordered = False, start = 0, items = [ plainItem "one", plainItem "two" ] } ]
                    |> Query.find [ tag "ul" ]
                    |> Expect.all
                        [ Query.findAll [ tag "li" ] >> Query.count (Expect.equal 2)
                        , Query.findAll [ tag "li" ] >> Query.index 0 >> Query.has [ text "one" ]
                        , Query.findAll [ tag "li" ] >> Query.index 1 >> Query.has [ text "two" ]
                        ]
        , test "a numbered list is an ol that carries its start" <|
            \_ ->
                whyCard [ ListBlock { ordered = True, start = 3, items = [ plainItem "three", plainItem "four" ] } ]
                    |> Query.find [ tag "ol", attribute (Html.Attributes.start 3) ]
                    |> Query.findAll [ tag "li" ]
                    |> Query.count (Expect.equal 2)
        , test "a task item starts with a disabled unchecked checkbox, a done one with a checked one" <|
            \_ ->
                whyCard [ ListBlock { ordered = False, start = 0, items = [ { task = Just False, blocks = [ Paragraph [ Text "todo" ] ] }, { task = Just True, blocks = [ Paragraph [ Text "done" ] ] }, plainItem "plain" ] } ]
                    |> Query.findAll [ tag "li" ]
                    |> Expect.all
                        [ Query.index 0 >> Query.find [ tag "input", checkbox, disabled ] >> Query.hasNot [ checked ]
                        , Query.index 1 >> Query.find [ tag "input", checkbox, disabled, checked ] >> Query.has [ tag "input" ]
                        , Query.index 2 >> Query.hasNot [ tag "input" ]
                        ]
        , test "a table has th cells under thead and td cells under tbody, each with its alignment" <|
            \_ ->
                whyCard
                    [ Table
                        { align = [ AlignLeft, AlignCenter, AlignRight, AlignNone ]
                        , head = [ [ Text "a" ], [ Text "b" ], [ Text "c" ], [ Text "d" ] ]
                        , rows = [ [ [ Text "1" ], [ Text "2" ], [ Text "3" ], [ Text "4" ] ] ]
                        }
                    ]
                    |> Query.find [ tag "table" ]
                    |> Expect.all
                        [ Query.find [ tag "thead" ] >> Query.findAll [ tag "th" ] >> Query.count (Expect.equal 4)
                        , Query.find [ tag "tbody" ] >> Query.findAll [ tag "td" ] >> Query.count (Expect.equal 4)
                        , Query.find [ tag "thead" ] >> Query.findAll [ tag "th" ] >> Query.index 0 >> Query.has [ text "a", align "left" ]
                        , Query.find [ tag "thead" ] >> Query.findAll [ tag "th" ] >> Query.index 1 >> Query.has [ align "center" ]
                        , Query.find [ tag "tbody" ] >> Query.findAll [ tag "td" ] >> Query.index 2 >> Query.has [ text "3", align "right" ]
                        , Query.find [ tag "tbody" ] >> Query.findAll [ tag "td" ] >> Query.index 3 >> Query.hasNot [ attribute (Html.Attributes.attribute "align" "none") ]
                        , Query.find [ tag "tbody" ] >> Query.findAll [ tag "td" ] >> Query.index 3 >> Query.has [ text "4" ]
                        ]
        , test "a code block is a pre holding a code whose classed tokens are spans of tok- and plain tokens are text" <|
            \_ ->
                whyCard [ CodeBlock { language = "go", tokens = [ { class = "kd", text = "func" }, { class = "", text = " main" }, { class = "p", text = "()" } ] } ]
                    |> Query.find [ tag "pre" ]
                    |> Query.find [ tag "code" ]
                    |> Expect.all
                        [ Query.findAll [ tag "span" ] >> Query.count (Expect.equal 2)
                        , Query.find [ tag "span", class "tok-kd" ] >> Query.has [ exactText "func" ]
                        , Query.find [ tag "span", class "tok-p" ] >> Query.has [ exactText "()" ]
                        , Query.has [ text " main" ]
                        ]
        ]


inlineSuite : Test
inlineSuite =
    describe "an inline of the why"
        [ describe "is drawn as its element"
            (List.map drawsAs
                [ ( "emphasis is an em", [ Paragraph [ Emphasis [ Text "soft" ] ] ], ( [ tag "em" ], [ text "soft" ] ) )
                , ( "strong is a strong", [ Paragraph [ Strong [ Text "loud" ] ] ], ( [ tag "strong" ], [ text "loud" ] ) )
                , ( "strike is an s", [ Paragraph [ Strike [ Text "gone" ] ] ], ( [ tag "s" ], [ text "gone" ] ) )
                , ( "inline code is a code", [ Paragraph [ Text "read ", Code "go.mod" ] ], ( [ tag "code" ], [ exactText "go.mod" ] ) )
                , ( "a nested inline is drawn inside its parent", [ Paragraph [ Strong [ Emphasis [ Text "both" ] ] ] ], ( [ tag "strong" ], [ tag "em", text "both" ] ) )
                ]
            )
        , test "a break is a br between the texts around it" <|
            \_ ->
                whyCard [ Paragraph [ Text "Where it stands.", Break, Text "What waits on it." ] ]
                    |> Query.find [ tag "p" ]
                    |> Expect.all
                        [ Query.findAll [ tag "br" ] >> Query.count (Expect.equal 1)
                        , Query.has [ text "Where it stands.", text "What waits on it." ]
                        ]
        , test "markdown characters in a text are shown as written" <|
            \_ ->
                whyCard [ Paragraph [ Text "<b>bold</b> **not**" ] ]
                    |> Expect.all
                        [ Query.has [ text "<b>bold</b> **not**" ]
                        , Query.hasNot [ tag "b" ]
                        , Query.hasNot [ tag "strong" ]
                        ]
        ]


linkSuite : Test
linkSuite =
    describe "a link of the why"
        [ test "a web link is an a with href, target _blank and rel noopener noreferrer" <|
            \_ ->
                whyCard [ Paragraph [ Link Web "https://example.com/x" [ Text "the site" ] ] ]
                    |> Query.find [ tag "a" ]
                    |> Query.has
                        [ attribute (Html.Attributes.href "https://example.com/x")
                        , attribute (Html.Attributes.target "_blank")
                        , attribute (Html.Attributes.rel "noopener noreferrer")
                        , text "the site"
                        ]
        , test "a path link is a span with its target in data-target, no a and no href" <|
            \_ ->
                whyCard [ Paragraph [ Link Path "internal/board/board.go" [ Text "board.go" ] ] ]
                    |> Expect.all
                        [ Query.find [ dataPart "path-link" ] >> Query.has [ tag "span", dataTarget "internal/board/board.go", text "board.go" ]
                        , Query.findAll [ tag "a" ] >> Query.count (Expect.equal 0)
                        ]
        , test "a web link to http:// is also an a with href, target _blank and rel noopener noreferrer" <|
            \_ ->
                whyCard [ Paragraph [ Link Web "http://example.com" [ Text "plain site" ] ] ]
                    |> Query.find [ tag "a" ]
                    |> Query.has
                        [ attribute (Html.Attributes.href "http://example.com")
                        , attribute (Html.Attributes.target "_blank")
                        , attribute (Html.Attributes.rel "noopener noreferrer")
                        , text "plain site"
                        ]
        , describe "a link whose target does not itself start with http:// or https:// draws no href, whatever kind the tree says, and shows its label as plain text"
            (List.map drawsLabelOnly
                [ ( "a control character before javascript:", Web, "\u{0001}javascript:alert(document.domain)" )
                , ( "a vscode:// target", Web, "vscode://file/etc/hosts" )
                , ( "a leading space before https://", Web, " https://x" )
                , ( "a javascript: target", Web, "javascript:alert(1)" )
                , ( "an other link to https://", Other, "https://example.com/a" )
                , ( "an ftp:// target", Web, "ftp://x" )
                , ( "a single slash after https:", Web, "https:/x" )
                , ( "no slashes after https:", Web, "https:x" )
                ]
            )
        , describe "a web link whose scheme is http or https in any letter case is an a with the target unchanged"
            (List.map drawsAnchorAsGiven
                [ ( "HTTPS://", "HTTPS://example.com" )
                , ( "Http://", "Http://example.com" )
                , ( "HTTP://", "HTTP://example.com/a?b=C" )
                ]
            )
        , test "any other link is only its label" <|
            \_ ->
                whyCard [ Paragraph [ Text "write ", Link Other "mailto:a@b.c" [ Strong [ Text "to us" ] ] ] ]
                    |> Query.find [ tag "p" ]
                    |> Expect.all
                        [ Query.findAll [ tag "a" ] >> Query.count (Expect.equal 0)
                        , Query.findAll [ dataPart "path-link" ] >> Query.count (Expect.equal 0)
                        , Query.find [ tag "strong" ] >> Query.has [ text "to us" ]
                        , Query.hasNot [ text "mailto" ]
                        ]
        ]


beadSuite : Test
beadSuite =
    describe "a bead id in the why"
        [ describe "becomes a bead-link in every text run"
            (List.map linksOnce
                [ ( "text", [ Paragraph [ Text "see dk-12 now" ] ] )
                , ( "inline code", [ Paragraph [ Code "dk-12" ] ] )
                , ( "emphasis", [ Paragraph [ Emphasis [ Text "see dk-12" ] ] ] )
                , ( "strong", [ Paragraph [ Strong [ Text "see dk-12" ] ] ] )
                , ( "strike", [ Paragraph [ Strike [ Text "see dk-12" ] ] ] )
                , ( "a table cell", [ Table { align = [ AlignNone ], head = [ [ Text "id" ] ], rows = [ [ [ Text "dk-12" ] ] ] } ] )
                , ( "a table head", [ Table { align = [ AlignNone ], head = [ [ Text "dk-12" ] ], rows = [] } ] )
                , ( "a list item", [ ListBlock { ordered = False, start = 0, items = [ plainItem "dk-12" ] } ] )
                , ( "a quote", [ Quote [ Paragraph [ Text "dk-12" ] ] ] )
                , ( "a code block token", [ CodeBlock { language = "go", tokens = [ { class = "c1", text = "// dk-12" } ] } ] )
                , ( "a code block text with no class", [ CodeBlock { language = "", tokens = [ { class = "", text = "dk-12" } ] } ] )
                ]
            )
        , test "an inline code keeps its id in a bead-link inside the code" <|
            \_ ->
                whyCard [ Paragraph [ Code "dk-12" ] ]
                    |> Query.find [ tag "code" ]
                    |> Query.find [ dataPart "bead-link" ]
                    |> Query.has [ tag "a", exactText "dk-12" ]
        , test "clicking the link sends the id to onBead" <|
            \_ ->
                whyCard [ Paragraph [ Text "see dk-12 now" ] ]
                    |> Query.find [ dataPart "bead-link" ]
                    |> Event.simulate Event.click
                    |> Event.expect (OpenedBead "dk-12")
        , test "the words around the id stay text" <|
            \_ ->
                whyCard [ Paragraph [ Text "see dk-12 now" ] ]
                    |> Query.has [ text "see ", text " now" ]
        , test "an id split over several code tokens is one link wrapping all of them" <|
            \_ ->
                whyCard [ CodeBlock { language = "go", tokens = [ { class = "c1", text = "// " }, { class = "nx", text = "dk" }, { class = "o", text = "-" }, { class = "mi", text = "5lb" }, { class = "p", text = "." }, { class = "mi", text = "2" } ] } ]
                    |> Expect.all
                        [ Query.findAll [ dataPart "bead-link" ] >> Query.count (Expect.equal 1)
                        , Query.find [ dataPart "bead-link" ]
                            >> Expect.all
                                [ Query.has [ tag "a" ]
                                , Query.findAll [ tag "span" ] >> Query.count (Expect.equal 5)
                                , Query.find [ class "tok-nx" ] >> Query.has [ exactText "dk" ]
                                , Query.find [ class "tok-mi", containing [ exactText "5lb" ] ] >> Query.has [ tag "span" ]
                                , Query.find [ class "tok-p" ] >> Query.has [ exactText "." ]
                                , Event.simulate Event.click >> Event.expect (OpenedBead "dk-5lb.2")
                                ]
                        , Query.find [ class "tok-c1" ] >> Query.has [ exactText "// " ]
                        ]
        , test "an id and the plain text around it in one token with no class are cut to the right characters" <|
            \_ ->
                whyCard [ CodeBlock { language = "", tokens = [ { class = "", text = "dk-1 middle dk-2" } ] } ]
                    |> Expect.all
                        [ Query.findAll [ dataPart "bead-link" ] >> Query.count (Expect.equal 2)
                        , Query.findAll [ dataPart "bead-link" ] >> Query.index 0 >> Query.has [ exactText "dk-1" ]
                        , Query.findAll [ dataPart "bead-link" ] >> Query.index 1 >> Query.has [ exactText "dk-2" ]
                        , Query.has [ text " middle " ]
                        ]
        , test "two ids side by side in one token are two links" <|
            \_ ->
                whyCard [ CodeBlock { language = "", tokens = [ { class = "", text = "dk-5lb.1 dk-5lb.2" } ] } ]
                    |> Query.findAll [ dataPart "bead-link" ]
                    |> Expect.all
                        [ Query.count (Expect.equal 2)
                        , Query.index 0 >> Expect.all [ Query.has [ exactText "dk-5lb.1" ], Event.simulate Event.click >> Event.expect (OpenedBead "dk-5lb.1") ]
                        , Query.index 1 >> Expect.all [ Query.has [ exactText "dk-5lb.2" ], Event.simulate Event.click >> Event.expect (OpenedBead "dk-5lb.2") ]
                        ]
        , test "an id cut between two classed tokens is one link wrapping both pieces" <|
            \_ ->
                whyCard [ CodeBlock { language = "go", tokens = [ { class = "kd", text = "dk-5l" }, { class = "nx", text = "b.2" } ] } ]
                    |> Expect.all
                        [ Query.findAll [ dataPart "bead-link" ] >> Query.count (Expect.equal 1)
                        , Query.find [ dataPart "bead-link" ]
                            >> Expect.all
                                [ Query.find [ class "tok-kd" ] >> Query.has [ exactText "dk-5l" ]
                                , Query.find [ class "tok-nx" ] >> Query.has [ exactText "b.2" ]
                                , Event.simulate Event.click >> Event.expect (OpenedBead "dk-5lb.2")
                                ]
                        ]
        , test "an id in a classed token with plain tokens on both sides keeps the class inside the link" <|
            \_ ->
                whyCard [ CodeBlock { language = "go", tokens = [ { class = "", text = "a " }, { class = "kd", text = "dk-5lb.4" }, { class = "", text = " b" } ] } ]
                    |> Expect.all
                        [ Query.findAll [ dataPart "bead-link" ] >> Query.count (Expect.equal 1)
                        , Query.find [ dataPart "bead-link" ] >> Query.find [ class "tok-kd" ] >> Query.has [ exactText "dk-5lb.4" ]
                        , Query.has [ text "a ", text " b" ]
                        ]
        , test "multi-byte characters before an id leave the cut at the id" <|
            \_ ->
                whyCard [ CodeBlock { language = "", tokens = [ { class = "", text = "héllo 😀 dk-5lb.3 ünï" } ] } ]
                    |> Expect.all
                        [ Query.findAll [ dataPart "bead-link" ] >> Query.count (Expect.equal 1)
                        , Query.find [ dataPart "bead-link" ] >> Query.has [ exactText "dk-5lb.3" ]
                        , Query.has [ text "héllo 😀 ", text " ünï" ]
                        ]
        , test "a token of 4000 ids draws a link for each one" <|
            \_ ->
                whyCard [ CodeBlock { language = "", tokens = [ { class = "", text = String.repeat 4000 "dk-5lb.1 " } ] } ]
                    |> Query.findAll [ dataPart "bead-link" ]
                    |> Query.count (Expect.equal 4000)
        , test "an unknown prefix stays plain text" <|
            \_ ->
                whyCard [ Paragraph [ Text "see x-12 now" ] ]
                    |> Expect.all
                        [ Query.hasNot [ dataPart "bead-link" ]
                        , Query.has [ text "see x-12 now" ]
                        ]
        , describe "stays text inside the label of a link"
            (List.map staysText
                [ ( "web link", [ Paragraph [ Link Web "https://example.com" [ Text "see dk-12" ] ] ] )
                , ( "path link", [ Paragraph [ Link Path "a/b.go" [ Text "dk-12" ] ] ] )
                , ( "web link with code label", [ Paragraph [ Link Web "https://example.com" [ Code "dk-12" ] ] ] )
                , ( "web link with emphasised label", [ Paragraph [ Link Web "https://example.com" [ Emphasis [ Text "dk-12" ] ] ] ] )
                ]
            )
        , test "strike, a break and code inside the label of a link are drawn as s, br and code" <|
            \_ ->
                whyCard [ Paragraph [ Link Web "https://example.com" [ Strike [ Text "old" ], Break, Code "new" ] ] ]
                    |> Query.find [ tag "a" ]
                    |> Expect.all
                        [ Query.find [ tag "s" ] >> Query.has [ exactText "old" ]
                        , Query.findAll [ tag "br" ] >> Query.count (Expect.equal 1)
                        , Query.find [ tag "code" ] >> Query.has [ exactText "new" ]
                        ]
        , test "an id in the title of a detail in the option-details box is a bead-link" <|
            \_ ->
                optionBox (\c -> { c | options = [ "8080", "9090" ], details = [ { emptyDetail | title = "Why dk-12", body = "", bodyDoc = [], option = Just "9090" } ] }) "9090"
                    |> Query.find [ id "option-details-c1" ]
                    |> Query.find [ dataPart "bead-link" ]
                    |> Query.has [ tag "a", exactText "dk-12" ]
        , test "an id outside a link label still links beside a link" <|
            \_ ->
                whyCard [ Paragraph [ Link Web "https://example.com" [ Text "dk-12" ], Text " and dk-13" ] ]
                    |> Query.find [ dataPart "bead-link" ]
                    |> Query.has [ exactText "dk-13" ]
        ]


fileSuite : Test
fileSuite =
    describe "a file path in the why"
        [ test "in a text is a file-link that sends the path and its line" <|
            \_ ->
                whyCard [ Paragraph [ Text "see web/cart.go:12 now" ] ]
                    |> Query.find [ dataPart "file-link" ]
                    |> Expect.all
                        [ Query.has [ tag "a", exactText "web/cart.go:12" ]
                        , Event.simulate Event.click >> Event.expect (OpenedFile "web/cart.go" (Just 12))
                        ]
        , test "in an inline code is a file-link inside the code" <|
            \_ ->
                whyCard [ Paragraph [ Code "docs/a.md" ] ]
                    |> Query.find [ tag "code" ]
                    |> Query.find [ dataPart "file-link" ]
                    |> Expect.all
                        [ Query.has [ exactText "docs/a.md" ]
                        , Event.simulate Event.click >> Event.expect (OpenedFile "docs/a.md" Nothing)
                        ]
        , test "split over two code tokens is one file-link wrapping both pieces" <|
            \_ ->
                whyCard [ CodeBlock { language = "go", tokens = [ { class = "s", text = "\"web/" }, { class = "s", text = "cart.go\"" } ] } ]
                    |> Expect.all
                        [ Query.findAll [ dataPart "file-link" ] >> Query.count (Expect.equal 1)
                        , Query.find [ dataPart "file-link" ]
                            >> Expect.all
                                [ Query.findAll [ class "tok-s" ] >> Query.count (Expect.equal 2)
                                , Event.simulate Event.click >> Event.expect (OpenedFile "web/cart.go" Nothing)
                                ]
                        ]
        , test "inside a link's label stays text" <|
            \_ ->
                whyCard [ Paragraph [ Link Web "https://example.com" [ Text "web/cart.go" ] ] ]
                    |> Query.hasNot [ dataPart "file-link" ]
        , test "in a source's briefing doc links" <|
            \_ ->
                stackWith [ Paragraph [ Text "the cart, see docs/a.md" ] ]
                    |> Query.find [ dataPart "briefing" ]
                    |> Query.find [ dataPart "file-link" ]
                    |> Event.simulate Event.click
                    |> Event.expect (OpenedFile "docs/a.md" Nothing)
        ]


placeSuite : Test
placeSuite =
    describe "where a doc is drawn"
        [ test "an open detail's body is drawn from its doc" <|
            \_ ->
                cardOf (\c -> { c | details = [ { emptyDetail | body = "legacy", bodyDoc = [ Paragraph [ Strong [ Text "drawn" ] ] ] } ] })
                    |> Query.find [ tag "details" ]
                    |> Query.find [ dataPart "rich-text" ]
                    |> Expect.all
                        [ Query.find [ tag "strong" ] >> Query.has [ text "drawn" ]
                        , Query.hasNot [ text "legacy" ]
                        ]
        , test "an option's detail in the option-details box is drawn from its doc" <|
            \_ ->
                optionBox (\c -> { c | options = [ "8080", "9090" ], details = [ { emptyDetail | title = "Why 9090", body = "legacy", bodyDoc = [ ListBlock { ordered = False, start = 0, items = [ plainItem "free" ] } ], option = Just "9090" } ] }) "9090"
                    |> Query.find [ id "option-details-c1" ]
                    |> Query.find [ dataPart "rich-text" ]
                    |> Expect.all
                        [ Query.find [ tag "li" ] >> Query.has [ text "free" ]
                        , Query.hasNot [ text "legacy" ]
                        ]
        , test "the why is drawn from its doc and not from its raw text" <|
            \_ ->
                cardOf (\c -> { c | why = "legacy", whyDoc = [ Paragraph [ Emphasis [ Text "drawn" ] ] ] })
                    |> Expect.all
                        [ Query.find [ dataPart "suggestion" ] >> Query.find [ tag "em" ] >> Query.has [ text "drawn" ]
                        , Query.hasNot [ text "legacy" ]
                        ]
        , test "a source's briefing draws its first paragraph in the line and the blocks after it in the rest" <|
            \_ ->
                stackWith [ Paragraph [ Text "Where it stands." ], ListBlock { ordered = False, start = 0, items = [ plainItem "a" ] } ]
                    |> Query.find [ dataPart "briefing" ]
                    |> Expect.all
                        [ Query.find [ dataPart "first-line" ] >> Query.has [ text "Where it stands." ]
                        , Query.find [ dataPart "rest" ] >> Query.find [ tag "ul" ] >> Query.has [ tag "li" ]
                        ]
        , test "a bead id in a source's briefing doc links" <|
            \_ ->
                stackWith [ Paragraph [ Code "dk-7" ] ]
                    |> Query.find [ dataPart "briefing" ]
                    |> Query.find [ dataPart "bead-link" ]
                    |> Expect.all
                        [ Query.has [ exactText "dk-7" ]
                        , Event.simulate Event.click >> Event.expect (OpenedBead "dk-7")
                        ]
        , test "the question stays plain text, a backticked name shown with its backticks" <|
            \_ ->
                cardOf (\c -> { c | question = "Is `go.mod` right?" })
                    |> Query.find [ dataPart "question" ]
                    |> Expect.all
                        [ Query.has [ text "`go.mod`" ]
                        , Query.hasNot [ tag "code" ]
                        ]
        ]



-- helpers


plainItem : String -> RichText.Item
plainItem words =
    { task = Nothing, blocks = [ Paragraph [ Text words ] ] }


drawsAs : ( String, RichText.Doc, ( List Selector, List Selector ) ) -> Test
drawsAs ( name, doc, ( finder, holds ) ) =
    test name <|
        \_ ->
            whyCard doc
                |> Query.find finder
                |> Query.has holds


linksOnce : ( String, RichText.Doc ) -> Test
linksOnce ( name, doc ) =
    test name <|
        \_ ->
            whyCard doc
                |> Query.findAll [ dataPart "bead-link" ]
                |> Expect.all
                    [ Query.count (Expect.equal 1)
                    , Query.index 0 >> Query.has [ tag "a" ]
                    ]


drawsLabelOnly : ( String, LinkKind, String ) -> Test
drawsLabelOnly ( name, kind, linkTarget ) =
    test name <|
        \_ ->
            whyCard [ Paragraph [ Link kind linkTarget [ Text "the label" ] ] ]
                |> Expect.all
                    [ Query.findAll [ tag "a" ] >> Query.count (Expect.equal 0)
                    , Query.findAll [ dataPart "path-link" ] >> Query.count (Expect.equal 0)
                    , Query.has [ text "the label" ]
                    ]


drawsAnchorAsGiven : ( String, String ) -> Test
drawsAnchorAsGiven ( name, linkTarget ) =
    test name <|
        \_ ->
            whyCard [ Paragraph [ Link Web linkTarget [ Text "the label" ] ] ]
                |> Query.find [ tag "a" ]
                |> Query.has
                    [ attribute (Html.Attributes.href linkTarget)
                    , attribute (Html.Attributes.target "_blank")
                    , attribute (Html.Attributes.rel "noopener noreferrer")
                    , text "the label"
                    ]


staysText : ( String, RichText.Doc ) -> Test
staysText ( name, doc ) =
    test name <|
        \_ ->
            whyCard doc
                |> Query.hasNot [ dataPart "bead-link" ]


{-| The doc of a card's why, as the one rich text of a card with no details.
-}
whyCard : RichText.Doc -> Query.Single Msg
whyCard doc =
    cardOf (\c -> { c | whyDoc = offTheLine :: doc })
        |> Query.find [ dataPart "rich-text" ]


{-| An empty heading to start a why with: a why that does not start with a
paragraph is drawn whole as rich text, none of it on the suggestion line.
-}
offTheLine : RichText.Block
offTheLine =
    Heading 6 []


cardOf : (Board.Card -> Board.Card) -> Query.Single Msg
cardOf change =
    cardAt Nothing change


optionBox : (Board.Card -> Board.Card) -> String -> Query.Single Msg
optionBox change shown =
    cardAt (Just shown) change


cardAt : Maybe String -> (Board.Card -> Board.Card) -> Query.Single Msg
cardAt shown change =
    Piece.card
        { position = 1
        , card = change Fixtures.card
        , answer = Open
        , place = NoPlace
        , details = \_ -> True
        , optionDetails = shown
        , onPick = \_ -> OtherMsg
        , onPark = OtherMsg
        , onType = \_ -> OtherMsg
        , onUse = OtherMsg
        , onEnter = OtherMsg
        , onToggle = \_ _ -> OtherMsg
        , onFocus = OtherMsg
        , onChip = OtherMsg
        , onFieldFocus = OtherMsg
        , onFieldBlur = OtherMsg
        , onPress = Decode.fail "no press is heard"
        , earlier = { content = Piece.EarlierShort, onPress = OtherMsg }
        , above = ""
        , shift = Nothing
        , optionKeys = [ "a", "b" ]
        , typed = ""
        , prefixes = [ "dk" ]
        , onBead = OpenedBead
        , onBeadHover = \_ _ -> OtherMsg
        , onBeadLeave = OtherMsg
        , project = "/work/shop"
        , onFile = OpenedFile
        }
        |> Query.fromHtml


stackWith : RichText.Doc -> Query.Single Msg
stackWith briefing =
    Piece.stack
        { session = "session-a"
        , activity = Inactive
        , sources = [ ( "one", Just { name = "story-1", title = Nothing, briefing = briefing, open = False, cards = [ ( "one", Html.p [] [ Html.text "card one" ] ) ] } ) ]
        , answered = 0
        , total = 1
        , sending = Nothing
        , refused = Nothing
        , onSend = OtherMsg
        , prefixes = [ "dk" ]
        , onBead = OpenedBead
        , onBeadHover = \_ _ -> OtherMsg
        , onBeadLeave = OtherMsg
        , onToggleBriefing = \_ _ -> OtherMsg
        , waitingOpen = False
        , onToggleWaiting = \_ -> OtherMsg
        , project = "/work/shop"
        , onFile = OpenedFile
        , waiting = Nothing
        }
        |> Query.fromHtml


dataLevel : String -> Selector
dataLevel level =
    attribute (Html.Attributes.attribute "data-level" level)


dataTarget : String -> Selector
dataTarget target =
    attribute (Html.Attributes.attribute "data-target" target)


align : String -> Selector
align name =
    attribute (Html.Attributes.attribute "align" name)


checkbox : Selector
checkbox =
    attribute (Html.Attributes.type_ "checkbox")


disabled : Selector
disabled =
    attribute (Html.Attributes.disabled True)


checked : Selector
checked =
    attribute (Html.Attributes.checked True)
