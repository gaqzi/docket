module FilePanelTest exposing (suite)

import Api
import Board
import Expect
import Fixtures
import Html.Attributes
import Json.Decode as Decode
import Json.Encode as Encode
import Main
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, containing, exactText, text)


suite : Test
suite =
    describe "the file panel"
        [ linksInBoard
        , opening
        , arriving
        , closing
        , escape
        , persistence
        ]


linksInBoard : Test
linksInBoard =
    describe "paths in the board"
        [ test "a path in an ask is a link and a bare file name is not" <|
            \_ ->
                viewing withBoard
                    |> Query.find [ cardId "c1" ]
                    |> Expect.all
                        [ Query.findAll [ part "file-link" ] >> Query.count (Expect.equal 1)
                        , Query.has [ part "file-link", exactText "web/cart.go:3" ]
                        , Query.has [ text "README.md" ]
                        ]
        , test "clicking a path opens it with the ask's session and the path without its line" <|
            \_ ->
                viewing withBoard
                    |> Query.find [ cardId "c1" ]
                    |> Query.find [ part "file-link" ]
                    |> Event.simulate Event.click
                    |> Event.expect (Main.FileOpened "s1" "web/cart.go")
        , test "a path in an ask of the other session opens with that session" <|
            \_ ->
                viewing withBoard
                    |> Query.find [ cardId "c2" ]
                    |> Query.find [ part "file-link" ]
                    |> Event.simulate Event.click
                    |> Event.expect (Main.FileOpened "s2" "posts/a.md")
        , test "an absolute path links only under the ask's own project" <|
            \_ ->
                viewing withBoard
                    |> Query.find [ cardId "c2" ]
                    |> Query.findAll [ part "file-link" ]
                    |> Query.count (Expect.equal 1)
        , test "a path in a source's briefing opens with the session" <|
            \_ ->
                viewing withBoard
                    |> Query.find [ part "source", containing [ text "Briefing: the cart, see" ] ]
                    |> Query.find [ part "file-link", containing [ exactText "docs/a.md" ] ]
                    |> Event.simulate Event.click
                    |> Event.expect (Main.FileOpened "s1" "docs/a.md")
        ]


opening : Test
opening =
    describe "FileOpened"
        [ test "no panel is shown at first" <|
            \_ -> viewing withBoard |> Query.hasNot [ piece "file-panel" ]
        , test "it shows the panel loading, with the path" <|
            \_ ->
                viewing opened
                    |> Query.find [ piece "file-panel" ]
                    |> Expect.all
                        [ Query.has [ state "loading" ]
                        , Query.find [ part "path" ] >> Query.has [ exactText "web/cart.go" ]
                        ]
        , test "it asks for the file with the page id, the session and the path" <|
            \_ ->
                Main.requestsFor withBoard (Main.FileOpened "s1" "web/cart.go")
                    |> Expect.equal [ Api.fileRequest "page-1" "s1" "web/cart.go" ]
        , test "opening another file replaces the panel, loading again" <|
            \_ ->
                opened
                    |> update (Main.FileLoaded "s1" "web/cart.go" (Ok "package cart"))
                    |> update (Main.FileOpened "s1" "docs/a.md")
                    |> viewing
                    |> Expect.all
                        [ Query.findAll [ piece "file-panel" ] >> Query.count (Expect.equal 1)
                        , Query.find [ piece "file-panel" ] >> Query.has [ state "loading" ]
                        , Query.find [ part "path" ] >> Query.has [ exactText "docs/a.md" ]
                        , Query.hasNot [ part "text" ]
                        ]
        , test "opening a file closes an open bead panel" <|
            \_ ->
                withBoard
                    |> update (Main.BeadOpened "sh-12" "/work/shop")
                    |> update (Main.FileOpened "s1" "web/cart.go")
                    |> viewing
                    |> Expect.all
                        [ Query.hasNot [ piece "bead-panel" ]
                        , Query.has [ piece "file-panel" ]
                        ]
        , test "opening a bead closes an open file panel" <|
            \_ ->
                opened
                    |> update (Main.BeadOpened "sh-12" "/work/shop")
                    |> viewing
                    |> Expect.all
                        [ Query.hasNot [ piece "file-panel" ]
                        , Query.has [ piece "bead-panel" ]
                        ]
        , test "opening a file leaves the card, its typed text and focus as they were" <|
            \_ ->
                withBoard
                    |> update (Main.CardFocused "c1")
                    |> update (Main.TypedChanged "c1" "maybe")
                    |> update (Main.FileOpened "s1" "web/cart.go")
                    |> Expect.all
                        [ focusOf >> Expect.equal (Just "c1")
                        , viewing >> Query.has [ cardId "c1" ]
                        ]
        ]


arriving : Test
arriving =
    describe "FileLoaded"
        [ test "the text shows in the panel with its line breaks kept" <|
            \_ ->
                opened
                    |> update (Main.FileLoaded "s1" "web/cart.go" (Ok "package cart\n\n// Carts are kept a day.\n"))
                    |> viewing
                    |> Query.find [ piece "file-panel" ]
                    |> Expect.all
                        [ Query.has [ state "shown" ]
                        , Query.find [ part "path" ] >> Query.has [ exactText "web/cart.go" ]
                        , Query.find [ part "text" ]
                            >> Expect.all
                                [ Query.has [ text "package cart\n\n// Carts are kept a day.\n" ]
                                , Query.has [ attribute (Html.Attributes.style "white-space" "pre-wrap") ]
                                ]
                        ]
        , test "an error shows its text in the panel" <|
            \_ ->
                opened
                    |> update (Main.FileLoaded "s1" "web/cart.go" (Err "web/cart.go was not found in /work/shop"))
                    |> viewing
                    |> Query.find [ piece "file-panel" ]
                    |> Expect.all
                        [ Query.has [ state "error" ]
                        , Query.find [ part "error" ] >> Query.has [ exactText "web/cart.go was not found in /work/shop" ]
                        ]
        , test "an answer for a path the panel does not wait for leaves the panel unchanged" <|
            \_ ->
                opened
                    |> update (Main.FileOpened "s1" "docs/a.md")
                    |> update (Main.FileLoaded "s1" "web/cart.go" (Ok "package cart"))
                    |> viewing
                    |> Query.find [ piece "file-panel" ]
                    |> Expect.all
                        [ Query.has [ state "loading" ]
                        , Query.find [ part "path" ] >> Query.has [ exactText "docs/a.md" ]
                        ]
        , test "an error for a path the panel does not wait for leaves the panel unchanged" <|
            \_ ->
                opened
                    |> update (Main.FileOpened "s1" "docs/a.md")
                    |> update (Main.FileLoaded "s1" "web/cart.go" (Err "gone"))
                    |> viewing
                    |> Query.find [ piece "file-panel" ]
                    |> Query.has [ state "loading" ]
        , test "an answer for the same path in another session leaves the panel loading" <|
            \_ ->
                opened
                    |> update (Main.FileOpened "s2" "web/cart.go")
                    |> update (Main.FileLoaded "s1" "web/cart.go" (Ok "text of s1"))
                    |> viewing
                    |> Query.find [ piece "file-panel" ]
                    |> Expect.all
                        [ Query.has [ state "loading" ]
                        , Query.hasNot [ text "text of s1" ]
                        ]
        , test "a file that arrives after the panel was closed shows nothing" <|
            \_ ->
                opened
                    |> update Main.FileClosed
                    |> update (Main.FileLoaded "s1" "web/cart.go" (Ok "package cart"))
                    |> viewing
                    |> Query.hasNot [ piece "file-panel" ]
        , test "an arrival sets off no request" <|
            \_ ->
                Main.requestsFor opened (Main.FileLoaded "s1" "web/cart.go" (Ok "x")) |> Expect.equal []
        ]


closing : Test
closing =
    describe "FileClosed"
        [ test "it removes a loading panel" <|
            \_ -> opened |> update Main.FileClosed |> viewing |> Query.hasNot [ piece "file-panel" ]
        , test "it removes a shown panel" <|
            \_ ->
                opened
                    |> update (Main.FileLoaded "s1" "web/cart.go" (Ok "x"))
                    |> update Main.FileClosed
                    |> viewing
                    |> Query.hasNot [ piece "file-panel" ]
        , test "it removes an error panel" <|
            \_ ->
                opened
                    |> update (Main.FileLoaded "s1" "web/cart.go" (Err "nope"))
                    |> update Main.FileClosed
                    |> viewing
                    |> Query.hasNot [ piece "file-panel" ]
        , test "the close button sends FileClosed" <|
            \_ ->
                opened
                    |> update (Main.FileLoaded "s1" "web/cart.go" (Ok "x"))
                    |> viewing
                    |> Query.find [ piece "file-panel" ]
                    |> Query.find [ part "close" ]
                    |> Event.simulate Event.click
                    |> Event.expect Main.FileClosed
        , test "it sets off no request" <|
            \_ -> Main.requestsFor opened Main.FileClosed |> Expect.equal []
        ]


escape : Test
escape =
    describe "EscapePressed with a file panel"
        [ test "it closes the file panel when shown" <|
            \_ ->
                opened
                    |> update (Main.FileLoaded "s1" "web/cart.go" (Ok "x"))
                    |> update Main.EscapePressed
                    |> viewing
                    |> Query.hasNot [ piece "file-panel" ]
        , test "it closes the file panel while loading" <|
            \_ -> opened |> update Main.EscapePressed |> viewing |> Query.hasNot [ piece "file-panel" ]
        , test "the focused card stays focused" <|
            \_ ->
                withBoard
                    |> update (Main.CardFocused "c1")
                    |> update (Main.FileOpened "s1" "web/cart.go")
                    |> update (Main.FileLoaded "s1" "web/cart.go" (Ok "x"))
                    |> update Main.EscapePressed
                    |> Expect.all
                        [ focusOf >> Expect.equal (Just "c1")
                        , viewing >> Query.has [ cardId "c1" ]
                        ]
        , test "with the report box and the panel both open, it closes the report box first" <|
            \_ ->
                opened
                    |> update (Main.FileLoaded "s1" "web/cart.go" (Ok "x"))
                    |> update Main.ReportOpened
                    |> update Main.EscapePressed
                    |> viewing
                    |> Expect.all
                        [ Query.hasNot [ Test.Html.Selector.id "report-box" ]
                        , Query.has [ piece "file-panel" ]
                        ]
        , test "a second Escape then closes the file panel" <|
            \_ ->
                opened
                    |> update Main.ReportOpened
                    |> update Main.EscapePressed
                    |> update Main.EscapePressed
                    |> viewing
                    |> Expect.all
                        [ Query.hasNot [ Test.Html.Selector.id "report-box" ]
                        , Query.hasNot [ piece "file-panel" ]
                        ]
        ]


persistence : Test
persistence =
    describe "the file panel in a report"
        [ test "encodeModel and modelDecoder bring back a loading panel" <|
            \_ ->
                roundTripView opened
                    |> Query.find [ piece "file-panel" ]
                    |> Expect.all
                        [ Query.has [ state "loading" ]
                        , Query.find [ part "path" ] >> Query.has [ exactText "web/cart.go" ]
                        ]
        , test "encodeModel and modelDecoder bring back a shown panel with its text" <|
            \_ ->
                roundTripView (opened |> update (Main.FileLoaded "s1" "web/cart.go" (Ok "package cart\n")))
                    |> Query.find [ piece "file-panel" ]
                    |> Expect.all
                        [ Query.has [ state "shown" ]
                        , Query.find [ part "text" ] >> Query.has [ text "package cart\n" ]
                        ]
        , test "encodeModel and modelDecoder bring back an error panel with its text" <|
            \_ ->
                roundTripView (opened |> update (Main.FileLoaded "s1" "web/cart.go" (Err "web/cart.go is not text")))
                    |> Query.find [ piece "file-panel" ]
                    |> Expect.all
                        [ Query.has [ state "error" ]
                        , Query.find [ part "error" ] >> Query.has [ exactText "web/cart.go is not text" ]
                        ]
        , test "a model with no panel decodes with no panel" <|
            \_ -> roundTripView withBoard |> Query.hasNot [ piece "file-panel" ]
        , test "a model whose JSON has no file key decodes with no file panel" <|
            \_ ->
                Main.encodeModel withBoard
                    |> Decode.decodeValue (Decode.keyValuePairs Decode.value)
                    |> Result.map (List.filter (\( key, _ ) -> key /= "file") >> Encode.object)
                    |> Result.andThen (Decode.decodeValue Main.modelDecoder)
                    |> Result.map (viewing >> Query.hasNot [ piece "file-panel" ])
                    |> Result.withDefault (Expect.fail "a model without a file key did not decode")
        , test "a model with no panel encodes the file as null" <|
            \_ ->
                Main.encodeModel withBoard
                    |> Decode.decodeValue (Decode.field "file" (Decode.null "closed"))
                    |> Expect.equal (Ok "closed")
        , test "replaying the opening and the arrival recreates the open panel" <|
            \_ ->
                Main.restore
                    [ Main.FileOpened "s1" "web/cart.go", Main.FileLoaded "s1" "web/cart.go" (Ok "package cart") ]
                    withBoard
                    |> viewing
                    |> Query.find [ piece "file-panel" ]
                    |> Expect.all
                        [ Query.has [ state "shown" ]
                        , Query.find [ part "text" ] >> Query.has [ text "package cart" ]
                        ]
        , test "replaying an opening, an arrival and a close leaves no panel" <|
            \_ ->
                Main.restore
                    [ Main.FileOpened "s1" "web/cart.go", Main.FileLoaded "s1" "web/cart.go" (Ok "x"), Main.FileClosed ]
                    withBoard
                    |> viewing
                    |> Query.hasNot [ piece "file-panel" ]
        , test "the messages of an opening are kept in the history" <|
            \_ ->
                opened
                    |> update (Main.FileLoaded "s1" "web/cart.go" (Ok "x"))
                    |> update Main.EscapePressed
                    |> Main.messages
                    |> List.drop 1
                    |> Expect.equal [ Main.FileOpened "s1" "web/cart.go", Main.FileLoaded "s1" "web/cart.go" (Ok "x"), Main.EscapePressed ]
        ]


linking : Board.Board
linking =
    { seq = 1
    , prefixes = [ "sh" ]
    , units = []
    , sessions =
        [ { session = "s1"
          , project = "/work/shop"
          , cards =
                [ { card
                    | id = "c1"
                    , briefing = "the cart, see docs/a.md"
                    , question = "Does web/cart.go:3 keep carts? README.md says so."
                  }
                ]
          }
        , { session = "s2"
          , project = "/work/blog"
          , cards = [ { card | id = "c2", source = "story-2", briefing = "the blog", question = "Read posts/a.md and /work/shop/b.md" } ]
          }
        ]
    }


card : Board.Card
card =
    Fixtures.card


withBoard : Main.Model
withBoard =
    update (Main.BoardLoaded Nothing (Ok linking)) Fixtures.fresh


opened : Main.Model
opened =
    update (Main.FileOpened "s1" "web/cart.go") withBoard


update : Main.Msg -> Main.Model -> Main.Model
update msg m =
    Main.update msg m |> Tuple.first


viewing : Main.Model -> Query.Single Main.Msg
viewing m =
    Main.view m |> Query.fromHtml


roundTripView : Main.Model -> Query.Single Main.Msg
roundTripView m =
    Decode.decodeValue Main.modelDecoder (Main.encodeModel m)
        |> Result.withDefault Fixtures.fresh
        |> viewing


focusOf : Main.Model -> Maybe String
focusOf m =
    Main.encodeModel m
        |> Decode.decodeValue (Decode.field "focused" (Decode.nullable Decode.string))
        |> Result.withDefault (Just "undecodable")


cardId : String -> Test.Html.Selector.Selector
cardId name =
    Test.Html.Selector.id ("card-" ++ name)


piece : String -> Test.Html.Selector.Selector
piece name =
    attribute (Html.Attributes.attribute "data-piece" name)


state : String -> Test.Html.Selector.Selector
state name =
    attribute (Html.Attributes.attribute "data-state" name)


part : String -> Test.Html.Selector.Selector
part name =
    attribute (Html.Attributes.attribute "data-part" name)
