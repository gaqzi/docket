module FilePanelTest exposing (suite)

import Api
import Board
import Expect
import Fixtures
import Html.Attributes
import Json.Decode as Decode
import Json.Encode as Encode
import Main
import Piece
import RichText
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, containing, exactText, tag, text)


suite : Test
suite =
    describe "the file panel"
        [ linksInBoard
        , opening
        , arriving
        , closing
        , escape
        , persistence
        , reportPage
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
        , test "clicking a path opens it with the ask's session, the path without its line and the line" <|
            \_ ->
                viewing withBoard
                    |> Query.find [ cardId "c1" ]
                    |> Query.find [ part "file-link" ]
                    |> Event.simulate Event.click
                    |> Event.expect (Main.FileOpened "s1" "web/cart.go" (Just 3))
        , test "a path in an ask of the other session opens with that session" <|
            \_ ->
                viewing withBoard
                    |> Query.find [ cardId "c2" ]
                    |> Query.find [ part "file-link" ]
                    |> Event.simulate Event.click
                    |> Event.expect (Main.FileOpened "s2" "posts/a.md" Nothing)
        , test "an absolute path links only under the ask's own project" <|
            \_ ->
                viewing withBoard
                    |> Query.find [ cardId "c2" ]
                    |> Query.findAll [ part "file-link" ]
                    |> Query.count (Expect.equal 1)
        , test "an absolute path with a line opens with the path as written and the line" <|
            \_ ->
                Main.update (Main.BoardLoaded Nothing (Ok absoluteBoard)) Fixtures.fresh
                    |> Tuple.first
                    |> viewing
                    |> Query.find [ cardId "c1" ]
                    |> Query.find [ part "file-link" ]
                    |> Expect.all
                        [ Query.has [ exactText "/work/shop/web/cart.go:3" ]
                        , Event.simulate Event.click >> Event.expect (Main.FileOpened "s1" "/work/shop/web/cart.go" (Just 3))
                        ]
        , test "a path in a source's briefing opens with the session" <|
            \_ ->
                viewing withBoard
                    |> Query.find [ part "source", containing [ text "the cart, see" ] ]
                    |> Query.find [ part "file-link", containing [ exactText "docs/a.md" ] ]
                    |> Event.simulate Event.click
                    |> Event.expect (Main.FileOpened "s1" "docs/a.md" Nothing)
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
                Main.requestsFor withBoard (Main.FileOpened "s1" "web/cart.go" Nothing)
                    |> Expect.equal [ Api.fileRequest "page-1" "s1" "web/cart.go" ]
        , test "the request is the same whatever line is asked" <|
            \_ ->
                Main.requestsFor withBoard (Main.FileOpened "s1" "web/cart.go" (Just 3))
                    |> Expect.equal (Main.requestsFor withBoard (Main.FileOpened "s1" "web/cart.go" Nothing))
        , test "the request for a line is still the plain file request" <|
            \_ ->
                Main.requestsFor withBoard (Main.FileOpened "s1" "web/cart.go" (Just 3))
                    |> Expect.equal [ Api.fileRequest "page-1" "s1" "web/cart.go" ]
        , test "opening another file replaces the panel, loading again" <|
            \_ ->
                opened
                    |> update (Main.FileLoaded "s1" "web/cart.go" (Ok (Piece.FileShown "package cart")))
                    |> update (Main.FileOpened "s1" "docs/a.md" Nothing)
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
                    |> update (Main.FileOpened "s1" "web/cart.go" Nothing)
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
                    |> update (Main.FileOpened "s1" "web/cart.go" Nothing)
                    |> Expect.all
                        [ focusOf >> Expect.equal (Just "c1")
                        , viewing >> Query.has [ cardId "c1" ]
                        ]
        ]


arriving : Test
arriving =
    describe "FileLoaded"
        [ test "an image shows in the panel as an img drawn from a data URL of its type" <|
            \_ ->
                opened
                    |> update (Main.FileLoaded "s1" "web/cart.go" (Ok (Piece.FileImage "image/webp" "UklGRg==")))
                    |> viewing
                    |> Query.find [ piece "file-panel" ]
                    |> Expect.all
                        [ Query.has [ state "shown" ]
                        , Query.find [ part "image" ] >> Query.has [ tag "img", attribute (Html.Attributes.src "data:image/webp;base64,UklGRg==") ]
                        , Query.hasNot [ part "text" ]
                        ]
        , test "the text shows in the panel with its line breaks kept" <|
            \_ ->
                opened
                    |> update (Main.FileLoaded "s1" "web/cart.go" (Ok (Piece.FileShown "package cart\n\n// Carts are kept a day.\n")))
                    |> viewing
                    |> Query.find [ piece "file-panel" ]
                    |> Expect.all
                        [ Query.has [ state "shown" ]
                        , Query.find [ part "path" ] >> Query.has [ exactText "web/cart.go" ]
                        , Query.find [ part "text" ]
                            >> Expect.all
                                [ Query.has [ attribute (Html.Attributes.style "white-space" "pre-wrap") ]
                                , Query.findAll [ part "line" ] >> Query.count (Expect.equal 3)
                                , Query.findAll [ part "line" ] >> Query.index 0 >> Query.has [ exactText "package cart\n" ]
                                , Query.findAll [ part "line" ] >> Query.index 1 >> Query.has [ exactText "\n" ]
                                , Query.findAll [ part "line" ] >> Query.index 2 >> Query.has [ exactText "// Carts are kept a day.\n" ]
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
                        , Query.hasNot [ part "text" ]
                        ]
        , test "an answer for a path the panel does not wait for leaves the panel unchanged" <|
            \_ ->
                opened
                    |> update (Main.FileOpened "s1" "docs/a.md" Nothing)
                    |> update (Main.FileLoaded "s1" "web/cart.go" (Ok (Piece.FileShown "package cart")))
                    |> viewing
                    |> Query.find [ piece "file-panel" ]
                    |> Expect.all
                        [ Query.has [ state "loading" ]
                        , Query.find [ part "path" ] >> Query.has [ exactText "docs/a.md" ]
                        ]
        , test "an error for a path the panel does not wait for leaves the panel unchanged" <|
            \_ ->
                opened
                    |> update (Main.FileOpened "s1" "docs/a.md" Nothing)
                    |> update (Main.FileLoaded "s1" "web/cart.go" (Err "gone"))
                    |> viewing
                    |> Query.find [ piece "file-panel" ]
                    |> Query.has [ state "loading" ]
        , test "an answer for the same path in another session leaves the panel loading" <|
            \_ ->
                opened
                    |> update (Main.FileOpened "s2" "web/cart.go" Nothing)
                    |> update (Main.FileLoaded "s1" "web/cart.go" (Ok (Piece.FileShown "text of s1")))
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
                    |> update (Main.FileLoaded "s1" "web/cart.go" (Ok (Piece.FileShown "package cart")))
                    |> viewing
                    |> Query.hasNot [ piece "file-panel" ]
        , test "a line the file has marks that line alone and no other" <|
            \_ ->
                openedAt (Just 3)
                    |> update (Main.FileLoaded "s1" "web/cart.go" (Ok (Piece.FileShown cartText)))
                    |> viewing
                    |> Query.find [ piece "file-panel" ]
                    |> Query.findAll [ marked ]
                    |> Expect.all
                        [ Query.count (Expect.equal 1)
                        , Query.index 0 >> Query.has [ lineNo 3, exactText "// Carts are kept a day.\n" ]
                        ]
        , test "a line past the last marks none and shows the whole text" <|
            \_ ->
                openedAt (Just 4)
                    |> update (Main.FileLoaded "s1" "web/cart.go" (Ok (Piece.FileShown cartText)))
                    |> viewing
                    |> Query.find [ piece "file-panel" ]
                    |> Expect.all
                        [ Query.findAll [ marked ] >> Query.count (Expect.equal 0)
                        , Query.find [ part "text" ] >> Query.findAll [ part "line" ] >> Query.count (Expect.equal 3)
                        , Query.find [ part "text" ] >> Query.findAll [ part "line" ] >> Query.index 0 >> Query.has [ exactText "package cart\n" ]
                        , Query.find [ part "text" ] >> Query.findAll [ part "line" ] >> Query.index 1 >> Query.has [ exactText "\n" ]
                        , Query.find [ part "text" ] >> Query.findAll [ part "line" ] >> Query.index 2 >> Query.has [ exactText "// Carts are kept a day.\n" ]
                        ]
        , test "line 0 marks none and shows the whole text" <|
            \_ ->
                openedAt (Just 0)
                    |> update (Main.FileLoaded "s1" "web/cart.go" (Ok (Piece.FileShown cartText)))
                    |> viewing
                    |> Query.find [ piece "file-panel" ]
                    |> Expect.all
                        [ Query.findAll [ marked ] >> Query.count (Expect.equal 0)
                        , Query.find [ part "text" ] >> Query.findAll [ part "line" ] >> Query.count (Expect.equal 3)
                        , Query.find [ part "text" ] >> Query.findAll [ part "line" ] >> Query.index 0 >> Query.has [ exactText "package cart\n" ]
                        , Query.find [ part "text" ] >> Query.findAll [ part "line" ] >> Query.index 1 >> Query.has [ exactText "\n" ]
                        , Query.find [ part "text" ] >> Query.findAll [ part "line" ] >> Query.index 2 >> Query.has [ exactText "// Carts are kept a day.\n" ]
                        ]
        , test "no line marks none" <|
            \_ ->
                openedAt Nothing
                    |> update (Main.FileLoaded "s1" "web/cart.go" (Ok (Piece.FileShown cartText)))
                    |> viewing
                    |> Query.findAll [ marked ]
                    |> Query.count (Expect.equal 0)
        , describe "fileLineScroll"
            [ test "a line the file has names the panel and that line" <|
                \_ -> Main.fileLineScroll "s1" "web/cart.go" (Ok (Piece.FileShown cartText)) (panelAt (Just 3)) |> Expect.equal (Just ( "file-panel", "file-line-3" ))
            , test "the first line is named" <|
                \_ -> Main.fileLineScroll "s1" "web/cart.go" (Ok (Piece.FileShown cartText)) (panelAt (Just 1)) |> Expect.equal (Just ( "file-panel", "file-line-1" ))
            , test "a line past the last names nothing" <|
                \_ -> Main.fileLineScroll "s1" "web/cart.go" (Ok (Piece.FileShown cartText)) (panelAt (Just 4)) |> Expect.equal Nothing
            , test "line 0 names nothing" <|
                \_ -> Main.fileLineScroll "s1" "web/cart.go" (Ok (Piece.FileShown cartText)) (panelAt (Just 0)) |> Expect.equal Nothing
            , test "a negative line names nothing" <|
                \_ -> Main.fileLineScroll "s1" "web/cart.go" (Ok (Piece.FileShown cartText)) (panelAt (Just -1)) |> Expect.equal Nothing
            , test "no line names nothing" <|
                \_ -> Main.fileLineScroll "s1" "web/cart.go" (Ok (Piece.FileShown cartText)) (panelAt Nothing) |> Expect.equal Nothing
            , test "an error names nothing" <|
                \_ -> Main.fileLineScroll "s1" "web/cart.go" (Err "gone") (panelAt (Just 3)) |> Expect.equal Nothing
            , test "an image names nothing" <|
                \_ -> Main.fileLineScroll "s1" "web/cart.go" (Ok (Piece.FileImage "image/png" "iVBORw0KGgo=")) (panelAt (Just 1)) |> Expect.equal Nothing
            , test "an answer for another session names nothing" <|
                \_ -> Main.fileLineScroll "s2" "web/cart.go" (Ok (Piece.FileShown cartText)) (panelAt (Just 3)) |> Expect.equal Nothing
            , test "an answer for another path names nothing" <|
                \_ -> Main.fileLineScroll "s1" "docs/a.md" (Ok (Piece.FileShown cartText)) (panelAt (Just 3)) |> Expect.equal Nothing
            , test "no panel names nothing" <|
                \_ -> Main.fileLineScroll "s1" "web/cart.go" (Ok (Piece.FileShown cartText)) Nothing |> Expect.equal Nothing
            ]
        , describe "inContentY"
            [ test "it subtracts the container's top and border and adds what is scrolled" <|
                \_ ->
                    Main.inContentY { containerY = 72, border = 1, elementY = 300, scrolled = 40 }
                        |> Expect.within (Expect.Absolute 0.001) 267
            , test "with no border it is the plain offset" <|
                \_ ->
                    Main.inContentY { containerY = 72, border = 0, elementY = 300, scrolled = 40 }
                        |> Expect.within (Expect.Absolute 0.001) 268
            ]
        , test "the arrival of a file asked with no line scrolls nowhere" <|
            \_ ->
                openedAt Nothing
                    |> Main.update (Main.FileLoaded "s1" "web/cart.go" (Ok (Piece.FileShown cartText)))
                    |> Tuple.second
                    |> Expect.equal Cmd.none
        , test "an error for a file asked at a line scrolls nowhere" <|
            \_ ->
                openedAt (Just 3)
                    |> Main.update (Main.FileLoaded "s1" "web/cart.go" (Err "gone"))
                    |> Tuple.second
                    |> Expect.equal Cmd.none
        , test "an arrival sets off no request" <|
            \_ ->
                Main.requestsFor opened (Main.FileLoaded "s1" "web/cart.go" (Ok (Piece.FileShown "x"))) |> Expect.equal []
        ]


closing : Test
closing =
    describe "FileClosed"
        [ test "it removes a loading panel" <|
            \_ -> opened |> update Main.FileClosed |> viewing |> Query.hasNot [ piece "file-panel" ]
        , test "it removes a shown panel" <|
            \_ ->
                opened
                    |> update (Main.FileLoaded "s1" "web/cart.go" (Ok (Piece.FileShown "x")))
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
                    |> update (Main.FileLoaded "s1" "web/cart.go" (Ok (Piece.FileShown "x")))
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
                    |> update (Main.FileLoaded "s1" "web/cart.go" (Ok (Piece.FileShown "x")))
                    |> update Main.EscapePressed
                    |> viewing
                    |> Query.hasNot [ piece "file-panel" ]
        , test "it closes the file panel while loading" <|
            \_ -> opened |> update Main.EscapePressed |> viewing |> Query.hasNot [ piece "file-panel" ]
        , test "the focused card stays focused" <|
            \_ ->
                withBoard
                    |> update (Main.CardFocused "c1")
                    |> update (Main.FileOpened "s1" "web/cart.go" Nothing)
                    |> update (Main.FileLoaded "s1" "web/cart.go" (Ok (Piece.FileShown "x")))
                    |> update Main.EscapePressed
                    |> Expect.all
                        [ focusOf >> Expect.equal (Just "c1")
                        , viewing >> Query.has [ cardId "c1" ]
                        ]
        , test "with the report box and the panel both open, it closes the report box first" <|
            \_ ->
                opened
                    |> update (Main.FileLoaded "s1" "web/cart.go" (Ok (Piece.FileShown "x")))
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
                roundTripView (opened |> update (Main.FileLoaded "s1" "web/cart.go" (Ok (Piece.FileShown "package cart\n"))))
                    |> Query.find [ piece "file-panel" ]
                    |> Expect.all
                        [ Query.has [ state "shown" ]
                        , Query.find [ part "text" ] >> Query.has [ text "package cart\n" ]
                        ]
        , test "encodeModel and modelDecoder bring back a shown panel with its image" <|
            \_ ->
                roundTripView (opened |> update (Main.FileLoaded "s1" "web/cart.go" (Ok (Piece.FileImage "image/png" "iVBORw0KGgo="))))
                    |> Query.find [ piece "file-panel" ]
                    |> Expect.all
                        [ Query.has [ state "shown" ]
                        , Query.find [ part "image" ] >> Query.has [ attribute (Html.Attributes.src "data:image/png;base64,iVBORw0KGgo=") ]
                        ]
        , test "replaying the opening and the arrival of an image recreates the image" <|
            \_ ->
                Main.restore
                    [ Main.FileOpened "s1" "web/shot.png" Nothing, Main.FileLoaded "s1" "web/shot.png" (Ok (Piece.FileImage "image/png" "iVBORw0KGgo=")) ]
                    withBoard
                    |> viewing
                    |> Query.find [ piece "file-panel" ]
                    |> Expect.all
                        [ Query.has [ state "shown" ]
                        , Query.find [ part "image" ] >> Query.has [ attribute (Html.Attributes.src "data:image/png;base64,iVBORw0KGgo=") ]
                        ]
        , test "encodeModel and modelDecoder bring back an error panel with its text" <|
            \_ ->
                roundTripView (opened |> update (Main.FileLoaded "s1" "web/cart.go" (Err "web/cart.go is not text")))
                    |> Query.find [ piece "file-panel" ]
                    |> Expect.all
                        [ Query.has [ state "error" ]
                        , Query.find [ part "error" ] >> Query.has [ exactText "web/cart.go is not text" ]
                        ]
        , test "encodeModel and modelDecoder bring back the marked line of a shown panel" <|
            \_ ->
                roundTripView (openedAt (Just 3) |> update (Main.FileLoaded "s1" "web/cart.go" (Ok (Piece.FileShown cartText))))
                    |> Query.find [ piece "file-panel" ]
                    |> Query.findAll [ marked ]
                    |> Expect.all
                        [ Query.count (Expect.equal 1)
                        , Query.index 0 >> Query.has [ lineNo 3 ]
                        ]
        , test "a panel encoded with no line key decodes with no line marked" <|
            \_ ->
                Main.encodeModel (openedAt (Just 3) |> update (Main.FileLoaded "s1" "web/cart.go" (Ok (Piece.FileShown cartText))))
                    |> withoutLineKey
                    |> Result.andThen (Decode.decodeValue Main.modelDecoder)
                    |> Result.map (viewing >> Query.findAll [ marked ] >> Query.count (Expect.equal 0))
                    |> Result.withDefault (Expect.fail "a panel without a line key did not decode")
        , test "replaying an opening at a line and its arrival recreates the mark" <|
            \_ ->
                Main.restore
                    [ Main.FileOpened "s1" "web/cart.go" (Just 3), Main.FileLoaded "s1" "web/cart.go" (Ok (Piece.FileShown cartText)) ]
                    withBoard
                    |> viewing
                    |> Query.findAll [ marked ]
                    |> Query.count (Expect.equal 1)
        , test "a model saved before images existed, whose shown panel keeps its text as text, still restores" <|
            \_ ->
                Main.encodeModel opened
                    |> Decode.decodeValue (Decode.keyValuePairs Decode.value)
                    |> Result.map
                        (List.map
                            (\( key, value ) ->
                                if key == "file" then
                                    ( key, Encode.object [ ( "session", Encode.string "s1" ), ( "path", Encode.string "web/cart.go" ), ( "state", Encode.string "shown" ), ( "text", Encode.string "package cart\n" ) ] )

                                else
                                    ( key, value )
                            )
                            >> Encode.object
                        )
                    |> Result.andThen (Decode.decodeValue Main.modelDecoder)
                    |> Result.map (viewing >> Query.find [ piece "file-panel" ])
                    |> Result.map
                        (Expect.all
                            [ Query.has [ state "shown" ]
                            , Query.find [ part "text" ] >> Query.has [ text "package cart\n" ]
                            ]
                        )
                    |> Result.withDefault (Expect.fail "a model with the old shown panel did not decode")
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
                    [ Main.FileOpened "s1" "web/cart.go" Nothing, Main.FileLoaded "s1" "web/cart.go" (Ok (Piece.FileShown "package cart")) ]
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
                    [ Main.FileOpened "s1" "web/cart.go" Nothing, Main.FileLoaded "s1" "web/cart.go" (Ok (Piece.FileShown "x")), Main.FileClosed ]
                    withBoard
                    |> viewing
                    |> Query.hasNot [ piece "file-panel" ]
        , test "the messages of an opening are kept in the history" <|
            \_ ->
                opened
                    |> update (Main.FileLoaded "s1" "web/cart.go" (Ok (Piece.FileShown "x")))
                    |> update Main.EscapePressed
                    |> Main.messages
                    |> List.drop 1
                    |> Expect.equal [ Main.FileOpened "s1" "web/cart.go" Nothing, Main.FileLoaded "s1" "web/cart.go" (Ok (Piece.FileShown "x")), Main.EscapePressed ]
        ]


reportPage : Test
reportPage =
    describe "an image in the report page"
        [ test "only the image still open is carried, and a report restores it" <|
            \_ ->
                withBoard
                    |> viewedImage "web/a.png" "AAAA"
                    |> closeThen (viewedImage "web/b.png" "BBBB")
                    |> pageOf
                    |> Expect.all
                        [ \p -> Expect.equal True (String.contains "BBBB" p.text)
                        , \p -> Expect.equal False (String.contains "AAAA" p.text)
                        , \p -> Expect.equal (Just (Piece.FileImage "image/png" "")) (loadedOf "web/a.png" p.messages)
                        , \p ->
                            Main.restore p.messages withBoard
                                |> viewing
                                |> Query.find [ piece "file-panel" ]
                                |> Query.find [ part "image" ]
                                |> Query.has [ attribute (Html.Attributes.src "data:image/png;base64,BBBB") ]
                        ]
        , test "a closed image leaves no data in the page and no panel on restore" <|
            \_ ->
                withBoard
                    |> viewedImage "web/a.png" "AAAA"
                    |> update Main.FileClosed
                    |> pageOf
                    |> Expect.all
                        [ \p -> Expect.equal False (String.contains "AAAA" p.text)
                        , \p -> Expect.equal (Just (Piece.FileImage "image/png" "")) (loadedOf "web/a.png" p.messages)
                        , \p -> Main.restore p.messages withBoard |> viewing |> Query.hasNot [ piece "file-panel" ]
                        ]
        , test "each further closed view of the same image adds under a kilobyte" <|
            \_ ->
                let
                    sizeAfter : Int -> Int
                    sizeAfter views =
                        List.foldl (\_ m -> viewedClosed (String.repeat 100000 "A") m) withBoard (List.range 1 views)
                            |> pageOf
                            |> .text
                            |> String.length
                in
                Expect.lessThan (19 * 1024) (sizeAfter 20 - sizeAfter 1)
        , test "a text file in the history is carried as it was" <|
            \_ ->
                opened
                    |> update (Main.FileLoaded "s1" "web/cart.go" (Ok (Piece.FileShown "package cart\n")))
                    |> closeThen (viewedImage "web/b.png" "BBBB")
                    |> pageOf
                    |> .messages
                    |> List.filter ((==) (Main.FileLoaded "s1" "web/cart.go" (Ok (Piece.FileShown "package cart\n"))))
                    |> List.length
                    |> Expect.equal 1
        , test "a page saved with the stripped image message decodes" <|
            \_ ->
                Main.encodeMsg (Main.FileLoaded "s1" "web/a.png" (Ok (Piece.FileImage "image/png" "")))
                    |> Decode.decodeValue Main.msgDecoder
                    |> Expect.equal (Ok (Main.FileLoaded "s1" "web/a.png" (Ok (Piece.FileImage "image/png" ""))))
        ]


viewedImage : String -> String -> Main.Model -> Main.Model
viewedImage path data m =
    m
        |> update (Main.FileOpened "s1" path Nothing)
        |> update (Main.FileLoaded "s1" path (Ok (Piece.FileImage "image/png" data)))


viewedClosed : String -> Main.Model -> Main.Model
viewedClosed data m =
    viewedImage "web/a.png" data m |> update Main.FileClosed


closeThen : (Main.Model -> Main.Model) -> Main.Model -> Main.Model
closeThen next m =
    update Main.FileClosed m |> next


pageOf : Main.Model -> { text : String, messages : List Main.Msg }
pageOf m =
    let
        page : Encode.Value
        page =
            Fixtures.filedPage { x = 0, y = 0 } m
    in
    { text = Encode.encode 0 page
    , messages =
        Decode.decodeValue Main.reportDecoder page
            |> Result.map .messages
            |> Result.withDefault []
    }


loadedOf : String -> List Main.Msg -> Maybe Piece.FileContent
loadedOf path msgs =
    msgs
        |> List.filterMap
            (\msg ->
                case msg of
                    Main.FileLoaded _ p (Ok content) ->
                        if p == path then
                            Just content

                        else
                            Nothing

                    _ ->
                        Nothing
            )
        |> List.head


linking : Board.Board
linking =
    { notifications = Nothing
    , reports = []
    , schedulerOn = False
    , schedulerRuns = []
    , feed = []
    , undo = Nothing
    , seq = 1
    , home = ""
    , running = []
    , prefixes = [ "sh" ]
    , units = []
    , sessions =
        [ { session = "s1"
          , project = "/work/shop"
          , cards =
                [ { card
                    | id = "c1"
                    , briefing = "the cart, see docs/a.md"
                    , briefingDoc = RichText.fromText "the cart, see docs/a.md"
                    , question = "Does web/cart.go:3 keep carts? README.md says so."
                  }
                ]
          , waiting = Nothing
          , firstPrompt = Nothing
          , landing = False
          , landNote = Nothing
          , closable = False
          , removed = False
          , ended = False
          , replacedBy = Nothing
          , idleSince = Nothing
          , name = Nothing
          , lastPrompt = Nothing
          , lastMessageDoc = []
          , scheduledFor = Nothing
          , messages = []
          }
        , { session = "s2"
          , project = "/work/blog"
          , cards = [ { card | id = "c2", source = "story-2", briefing = "the blog", briefingDoc = RichText.fromText "the blog", question = "Read posts/a.md and /work/shop/b.md" } ]
          , waiting = Nothing
          , firstPrompt = Nothing
          , landing = False
          , landNote = Nothing
          , closable = False
          , removed = False
          , ended = False
          , replacedBy = Nothing
          , idleSince = Nothing
          , name = Nothing
          , lastPrompt = Nothing
          , lastMessageDoc = []
          , scheduledFor = Nothing
          , messages = []
          }
        ]
    }


absoluteBoard : Board.Board
absoluteBoard =
    { notifications = Nothing
    , reports = []
    , schedulerOn = False
    , schedulerRuns = []
    , feed = []
    , undo = Nothing
    , seq = 1
    , home = ""
    , running = []
    , prefixes = [ "sh" ]
    , units = []
    , sessions =
        [ { session = "s1"
          , project = "/work/shop"
          , cards = [ { card | id = "c1", question = "See /work/shop/web/cart.go:3" } ]
          , waiting = Nothing
          , firstPrompt = Nothing
          , landing = False
          , landNote = Nothing
          , closable = False
          , removed = False
          , ended = False
          , replacedBy = Nothing
          , idleSince = Nothing
          , name = Nothing
          , lastPrompt = Nothing
          , lastMessageDoc = []
          , scheduledFor = Nothing
          , messages = []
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
    openedAt Nothing


panelAt : Maybe Int -> Maybe Main.FilePanel
panelAt line =
    Just { session = "s1", path = "web/cart.go", content = Piece.FileLoading, line = line }


openedAt : Maybe Int -> Main.Model
openedAt line =
    update (Main.FileOpened "s1" "web/cart.go" line) withBoard


withoutLineKey : Encode.Value -> Result Decode.Error Encode.Value
withoutLineKey encoded =
    encoded
        |> Decode.decodeValue (Decode.keyValuePairs Decode.value)
        |> Result.andThen
            (\pairs ->
                Decode.decodeValue (Decode.field "file" (Decode.keyValuePairs Decode.value)) encoded
                    |> Result.map
                        (\file ->
                            ( "file", file |> List.filter (\( key, _ ) -> key /= "line") |> Encode.object )
                                :: List.filter (\( key, _ ) -> key /= "file") pairs
                                |> Encode.object
                        )
            )


cartText : String
cartText =
    "package cart\n\n// Carts are kept a day.\n"


marked : Test.Html.Selector.Selector
marked =
    attribute (Html.Attributes.attribute "data-marked" "true")


lineNo : Int -> Test.Html.Selector.Selector
lineNo n =
    attribute (Html.Attributes.attribute "data-line" (String.fromInt n))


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
