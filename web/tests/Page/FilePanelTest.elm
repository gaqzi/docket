module Page.FilePanelTest exposing (suite)

import Connection.Requests as Requests
import Expect
import Fixtures exposing (card, emptyBoard, emptySession)
import Html.Attributes
import Json.Decode as Decode
import Json.Encode as Encode
import Kit.RichText as RichText
import Kit.Scroll as Scroll
import Main
import Page.Modals as Modals
import Page.Page as Page
import Reports.Reporter as Reporter
import State.Snapshot as Snapshot
import State.Snapshot.FileContent as FileContent
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, containing, exactText, tag, text)
import TestPage exposing (flags, update, viewing)
import TestQuery exposing (dataPart, dataPiece, dataState)
import Threads.Threads as Threads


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
                        [ Query.findAll [ dataPart "file-link" ] >> Query.count (Expect.equal 1)
                        , Query.has [ dataPart "file-link", exactText "web/cart.go:3" ]
                        , Query.has [ text "README.md" ]
                        ]
        , test "clicking a path opens it with the ask's session, the path without its line and the line" <|
            \_ ->
                viewing withBoard
                    |> Query.find [ cardId "c1" ]
                    |> Query.find [ dataPart "file-link" ]
                    |> Event.simulate Event.click
                    |> Event.expect (Page.ModalsMsg (Modals.FileOpened "s1" "web/cart.go" (Just 3)))
        , test "a path in an ask of the other session opens with that session" <|
            \_ ->
                viewing withBoard
                    |> Query.find [ cardId "c2" ]
                    |> Query.find [ dataPart "file-link" ]
                    |> Event.simulate Event.click
                    |> Event.expect (Page.ModalsMsg (Modals.FileOpened "s2" "posts/a.md" Nothing))
        , test "an absolute path links only under the ask's own project" <|
            \_ ->
                viewing withBoard
                    |> Query.find [ cardId "c2" ]
                    |> Query.findAll [ dataPart "file-link" ]
                    |> Query.count (Expect.equal 1)
        , test "an absolute path with a line opens with the path as written and the line" <|
            \_ ->
                update (TestPage.boardLoaded absoluteBoard) TestPage.fresh
                    |> viewing
                    |> Query.find [ cardId "c1" ]
                    |> Query.find [ dataPart "file-link" ]
                    |> Expect.all
                        [ Query.has [ exactText "/work/shop/web/cart.go:3" ]
                        , Event.simulate Event.click >> Event.expect (Page.ModalsMsg (Modals.FileOpened "s1" "/work/shop/web/cart.go" (Just 3)))
                        ]
        , test "a path in a source's briefing opens with the session" <|
            \_ ->
                viewing withBoard
                    |> Query.find [ dataPart "source", containing [ text "the cart, see" ] ]
                    |> Query.find [ dataPart "file-link", containing [ exactText "docs/a.md" ] ]
                    |> Event.simulate Event.click
                    |> Event.expect (Page.ModalsMsg (Modals.FileOpened "s1" "docs/a.md" Nothing))
        ]


opening : Test
opening =
    describe "FileOpened"
        [ test "no panel is shown at first" <|
            \_ -> viewing withBoard |> Query.hasNot [ dataPiece "file-panel" ]
        , test "it shows the panel loading, with the path" <|
            \_ ->
                viewing opened
                    |> Query.find [ dataPiece "file-panel" ]
                    |> Expect.all
                        [ Query.has [ dataState "loading" ]
                        , Query.find [ dataPart "path" ] >> Query.has [ exactText "web/cart.go" ]
                        ]
        , test "it asks for the file with the page id, the session and the path" <|
            \_ ->
                Main.requestsFor withBoard (Page.ModalsMsg (Modals.FileOpened "s1" "web/cart.go" Nothing))
                    |> Expect.equal [ Requests.fileRequest "page-1" "s1" "web/cart.go" ]
        , test "the request is the same whatever line is asked" <|
            \_ ->
                Main.requestsFor withBoard (Page.ModalsMsg (Modals.FileOpened "s1" "web/cart.go" (Just 3)))
                    |> Expect.equal (Main.requestsFor withBoard (Page.ModalsMsg (Modals.FileOpened "s1" "web/cart.go" Nothing)))
        , test "the request for a line is still the plain file request" <|
            \_ ->
                Main.requestsFor withBoard (Page.ModalsMsg (Modals.FileOpened "s1" "web/cart.go" (Just 3)))
                    |> Expect.equal [ Requests.fileRequest "page-1" "s1" "web/cart.go" ]
        , test "opening another file replaces the panel, loading again" <|
            \_ ->
                opened
                    |> update (Page.ModalsMsg (Modals.FileLoaded "s1" "web/cart.go" (Ok (FileContent.FileShown "package cart"))))
                    |> update (Page.ModalsMsg (Modals.FileOpened "s1" "docs/a.md" Nothing))
                    |> viewing
                    |> Expect.all
                        [ Query.findAll [ dataPiece "file-panel" ] >> Query.count (Expect.equal 1)
                        , Query.find [ dataPiece "file-panel" ] >> Query.has [ dataState "loading" ]
                        , Query.find [ dataPart "path" ] >> Query.has [ exactText "docs/a.md" ]
                        , Query.hasNot [ dataPart "text" ]
                        ]
        , test "opening a file closes an open bead panel" <|
            \_ ->
                withBoard
                    |> update (Page.ModalsMsg (Modals.BeadOpened "sh-12" "/work/shop"))
                    |> update (Page.ModalsMsg (Modals.FileOpened "s1" "web/cart.go" Nothing))
                    |> viewing
                    |> Expect.all
                        [ Query.hasNot [ dataPiece "bead-panel" ]
                        , Query.has [ dataPiece "file-panel" ]
                        ]
        , test "opening a bead closes an open file panel" <|
            \_ ->
                opened
                    |> update (Page.ModalsMsg (Modals.BeadOpened "sh-12" "/work/shop"))
                    |> viewing
                    |> Expect.all
                        [ Query.hasNot [ dataPiece "file-panel" ]
                        , Query.has [ dataPiece "bead-panel" ]
                        ]
        , test "opening a file leaves the card, its typed text and focus as they were" <|
            \_ ->
                withBoard
                    |> update (Page.ThreadsMsg (Threads.CardFocused "c1"))
                    |> update (Page.ThreadsMsg (Threads.TypedChanged "c1" "maybe"))
                    |> update (Page.ModalsMsg (Modals.FileOpened "s1" "web/cart.go" Nothing))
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
                    |> update (Page.ModalsMsg (Modals.FileLoaded "s1" "web/cart.go" (Ok (FileContent.FileImage "image/webp" "UklGRg=="))))
                    |> viewing
                    |> Query.find [ dataPiece "file-panel" ]
                    |> Expect.all
                        [ Query.has [ dataState "shown" ]
                        , Query.find [ dataPart "image" ] >> Query.has [ tag "img", attribute (Html.Attributes.src "data:image/webp;base64,UklGRg==") ]
                        , Query.hasNot [ dataPart "text" ]
                        ]
        , test "the text shows in the panel with its line breaks kept" <|
            \_ ->
                opened
                    |> update (Page.ModalsMsg (Modals.FileLoaded "s1" "web/cart.go" (Ok (FileContent.FileShown "package cart\n\n// Carts are kept a day.\n"))))
                    |> viewing
                    |> Query.find [ dataPiece "file-panel" ]
                    |> Expect.all
                        [ Query.has [ dataState "shown" ]
                        , Query.find [ dataPart "path" ] >> Query.has [ exactText "web/cart.go" ]
                        , Query.find [ dataPart "text" ]
                            >> Expect.all
                                [ Query.has [ attribute (Html.Attributes.style "white-space" "pre-wrap") ]
                                , Query.findAll [ dataPart "line" ] >> Query.count (Expect.equal 3)
                                , Query.findAll [ dataPart "line" ] >> Query.index 0 >> Query.has [ exactText "package cart\n" ]
                                , Query.findAll [ dataPart "line" ] >> Query.index 1 >> Query.has [ exactText "\n" ]
                                , Query.findAll [ dataPart "line" ] >> Query.index 2 >> Query.has [ exactText "// Carts are kept a day.\n" ]
                                ]
                        ]
        , test "an error shows its text in the panel" <|
            \_ ->
                opened
                    |> update (Page.ModalsMsg (Modals.FileLoaded "s1" "web/cart.go" (Err "web/cart.go was not found in /work/shop")))
                    |> viewing
                    |> Query.find [ dataPiece "file-panel" ]
                    |> Expect.all
                        [ Query.has [ dataState "error" ]
                        , Query.find [ dataPart "error" ] >> Query.has [ exactText "web/cart.go was not found in /work/shop" ]
                        , Query.hasNot [ dataPart "text" ]
                        ]
        , test "an answer for a path the panel does not wait for leaves the panel unchanged" <|
            \_ ->
                opened
                    |> update (Page.ModalsMsg (Modals.FileOpened "s1" "docs/a.md" Nothing))
                    |> update (Page.ModalsMsg (Modals.FileLoaded "s1" "web/cart.go" (Ok (FileContent.FileShown "package cart"))))
                    |> viewing
                    |> Query.find [ dataPiece "file-panel" ]
                    |> Expect.all
                        [ Query.has [ dataState "loading" ]
                        , Query.find [ dataPart "path" ] >> Query.has [ exactText "docs/a.md" ]
                        ]
        , test "an error for a path the panel does not wait for leaves the panel unchanged" <|
            \_ ->
                opened
                    |> update (Page.ModalsMsg (Modals.FileOpened "s1" "docs/a.md" Nothing))
                    |> update (Page.ModalsMsg (Modals.FileLoaded "s1" "web/cart.go" (Err "gone")))
                    |> viewing
                    |> Query.find [ dataPiece "file-panel" ]
                    |> Query.has [ dataState "loading" ]
        , test "an answer for the same path in another session leaves the panel loading" <|
            \_ ->
                opened
                    |> update (Page.ModalsMsg (Modals.FileOpened "s2" "web/cart.go" Nothing))
                    |> update (Page.ModalsMsg (Modals.FileLoaded "s1" "web/cart.go" (Ok (FileContent.FileShown "text of s1"))))
                    |> viewing
                    |> Query.find [ dataPiece "file-panel" ]
                    |> Expect.all
                        [ Query.has [ dataState "loading" ]
                        , Query.hasNot [ text "text of s1" ]
                        ]
        , test "a file that arrives after the panel was closed shows nothing" <|
            \_ ->
                opened
                    |> update (Page.ModalsMsg Modals.FileClosed)
                    |> update (Page.ModalsMsg (Modals.FileLoaded "s1" "web/cart.go" (Ok (FileContent.FileShown "package cart"))))
                    |> viewing
                    |> Query.hasNot [ dataPiece "file-panel" ]
        , test "a line the file has marks that line alone and no other" <|
            \_ ->
                openedAt (Just 3)
                    |> update (Page.ModalsMsg (Modals.FileLoaded "s1" "web/cart.go" (Ok (FileContent.FileShown cartText))))
                    |> viewing
                    |> Query.find [ dataPiece "file-panel" ]
                    |> Query.findAll [ marked ]
                    |> Expect.all
                        [ Query.count (Expect.equal 1)
                        , Query.index 0 >> Query.has [ lineNo 3, exactText "// Carts are kept a day.\n" ]
                        ]
        , test "a line past the last marks none and shows the whole text" <|
            \_ ->
                openedAt (Just 4)
                    |> update (Page.ModalsMsg (Modals.FileLoaded "s1" "web/cart.go" (Ok (FileContent.FileShown cartText))))
                    |> viewing
                    |> Query.find [ dataPiece "file-panel" ]
                    |> Expect.all
                        [ Query.findAll [ marked ] >> Query.count (Expect.equal 0)
                        , Query.find [ dataPart "text" ] >> Query.findAll [ dataPart "line" ] >> Query.count (Expect.equal 3)
                        , Query.find [ dataPart "text" ] >> Query.findAll [ dataPart "line" ] >> Query.index 0 >> Query.has [ exactText "package cart\n" ]
                        , Query.find [ dataPart "text" ] >> Query.findAll [ dataPart "line" ] >> Query.index 1 >> Query.has [ exactText "\n" ]
                        , Query.find [ dataPart "text" ] >> Query.findAll [ dataPart "line" ] >> Query.index 2 >> Query.has [ exactText "// Carts are kept a day.\n" ]
                        ]
        , test "line 0 marks none and shows the whole text" <|
            \_ ->
                openedAt (Just 0)
                    |> update (Page.ModalsMsg (Modals.FileLoaded "s1" "web/cart.go" (Ok (FileContent.FileShown cartText))))
                    |> viewing
                    |> Query.find [ dataPiece "file-panel" ]
                    |> Expect.all
                        [ Query.findAll [ marked ] >> Query.count (Expect.equal 0)
                        , Query.find [ dataPart "text" ] >> Query.findAll [ dataPart "line" ] >> Query.count (Expect.equal 3)
                        , Query.find [ dataPart "text" ] >> Query.findAll [ dataPart "line" ] >> Query.index 0 >> Query.has [ exactText "package cart\n" ]
                        , Query.find [ dataPart "text" ] >> Query.findAll [ dataPart "line" ] >> Query.index 1 >> Query.has [ exactText "\n" ]
                        , Query.find [ dataPart "text" ] >> Query.findAll [ dataPart "line" ] >> Query.index 2 >> Query.has [ exactText "// Carts are kept a day.\n" ]
                        ]
        , test "no line marks none" <|
            \_ ->
                openedAt Nothing
                    |> update (Page.ModalsMsg (Modals.FileLoaded "s1" "web/cart.go" (Ok (FileContent.FileShown cartText))))
                    |> viewing
                    |> Query.findAll [ marked ]
                    |> Query.count (Expect.equal 0)
        , describe "fileLineScroll"
            [ test "a line the file has names the panel and that line" <|
                \_ -> Modals.fileLineScroll "s1" "web/cart.go" (Ok (FileContent.FileShown cartText)) (panelAt (Just 3)) |> Expect.equal (Just ( "file-panel", "file-line-3" ))
            , test "the first line is named" <|
                \_ -> Modals.fileLineScroll "s1" "web/cart.go" (Ok (FileContent.FileShown cartText)) (panelAt (Just 1)) |> Expect.equal (Just ( "file-panel", "file-line-1" ))
            , test "a line past the last names nothing" <|
                \_ -> Modals.fileLineScroll "s1" "web/cart.go" (Ok (FileContent.FileShown cartText)) (panelAt (Just 4)) |> Expect.equal Nothing
            , test "line 0 names nothing" <|
                \_ -> Modals.fileLineScroll "s1" "web/cart.go" (Ok (FileContent.FileShown cartText)) (panelAt (Just 0)) |> Expect.equal Nothing
            , test "a negative line names nothing" <|
                \_ -> Modals.fileLineScroll "s1" "web/cart.go" (Ok (FileContent.FileShown cartText)) (panelAt (Just -1)) |> Expect.equal Nothing
            , test "no line names nothing" <|
                \_ -> Modals.fileLineScroll "s1" "web/cart.go" (Ok (FileContent.FileShown cartText)) (panelAt Nothing) |> Expect.equal Nothing
            , test "an error names nothing" <|
                \_ -> Modals.fileLineScroll "s1" "web/cart.go" (Err "gone") (panelAt (Just 3)) |> Expect.equal Nothing
            , test "an image names nothing" <|
                \_ -> Modals.fileLineScroll "s1" "web/cart.go" (Ok (FileContent.FileImage "image/png" "iVBORw0KGgo=")) (panelAt (Just 1)) |> Expect.equal Nothing
            , test "an answer for another session names nothing" <|
                \_ -> Modals.fileLineScroll "s2" "web/cart.go" (Ok (FileContent.FileShown cartText)) (panelAt (Just 3)) |> Expect.equal Nothing
            , test "an answer for another path names nothing" <|
                \_ -> Modals.fileLineScroll "s1" "docs/a.md" (Ok (FileContent.FileShown cartText)) (panelAt (Just 3)) |> Expect.equal Nothing
            , test "no panel names nothing" <|
                \_ -> Modals.fileLineScroll "s1" "web/cart.go" (Ok (FileContent.FileShown cartText)) Nothing |> Expect.equal Nothing
            ]
        , describe "inContentY"
            [ test "it subtracts the container's top and border and adds what is scrolled" <|
                \_ ->
                    Scroll.inContentY { containerY = 72, border = 1, elementY = 300, scrolled = 40 }
                        |> Expect.within (Expect.Absolute 0.001) 267
            , test "with no border it is the plain offset" <|
                \_ ->
                    Scroll.inContentY { containerY = 72, border = 0, elementY = 300, scrolled = 40 }
                        |> Expect.within (Expect.Absolute 0.001) 268
            ]
        , test "the arrival of a file asked with no line scrolls nowhere" <|
            \_ ->
                openedAt Nothing
                    |> Main.update (Page.ModalsMsg (Modals.FileLoaded "s1" "web/cart.go" (Ok (FileContent.FileShown cartText))))
                    |> Tuple.second
                    |> Expect.equal Cmd.none
        , test "an error for a file asked at a line scrolls nowhere" <|
            \_ ->
                openedAt (Just 3)
                    |> Main.update (Page.ModalsMsg (Modals.FileLoaded "s1" "web/cart.go" (Err "gone")))
                    |> Tuple.second
                    |> Expect.equal Cmd.none
        , test "an arrival sets off no request" <|
            \_ ->
                Main.requestsFor opened (Page.ModalsMsg (Modals.FileLoaded "s1" "web/cart.go" (Ok (FileContent.FileShown "x")))) |> Expect.equal []
        ]


closing : Test
closing =
    describe "FileClosed"
        [ test "it removes a loading panel" <|
            \_ -> opened |> update (Page.ModalsMsg Modals.FileClosed) |> viewing |> Query.hasNot [ dataPiece "file-panel" ]
        , test "it removes a shown panel" <|
            \_ ->
                opened
                    |> update (Page.ModalsMsg (Modals.FileLoaded "s1" "web/cart.go" (Ok (FileContent.FileShown "x"))))
                    |> update (Page.ModalsMsg Modals.FileClosed)
                    |> viewing
                    |> Query.hasNot [ dataPiece "file-panel" ]
        , test "it removes an error panel" <|
            \_ ->
                opened
                    |> update (Page.ModalsMsg (Modals.FileLoaded "s1" "web/cart.go" (Err "nope")))
                    |> update (Page.ModalsMsg Modals.FileClosed)
                    |> viewing
                    |> Query.hasNot [ dataPiece "file-panel" ]
        , test "the close button sends FileClosed" <|
            \_ ->
                opened
                    |> update (Page.ModalsMsg (Modals.FileLoaded "s1" "web/cart.go" (Ok (FileContent.FileShown "x"))))
                    |> viewing
                    |> Query.find [ dataPiece "file-panel" ]
                    |> Query.find [ dataPart "close" ]
                    |> Event.simulate Event.click
                    |> Event.expect (Page.ModalsMsg Modals.FileClosed)
        , test "it sets off no request" <|
            \_ -> Main.requestsFor opened (Page.ModalsMsg Modals.FileClosed) |> Expect.equal []
        ]


escape : Test
escape =
    describe "EscapePressed with a file panel"
        [ test "it closes the file panel when shown" <|
            \_ ->
                opened
                    |> update (Page.ModalsMsg (Modals.FileLoaded "s1" "web/cart.go" (Ok (FileContent.FileShown "x"))))
                    |> update Page.EscapePressed
                    |> viewing
                    |> Query.hasNot [ dataPiece "file-panel" ]
        , test "it closes the file panel while loading" <|
            \_ -> opened |> update Page.EscapePressed |> viewing |> Query.hasNot [ dataPiece "file-panel" ]
        , test "the focused card stays focused" <|
            \_ ->
                withBoard
                    |> update (Page.ThreadsMsg (Threads.CardFocused "c1"))
                    |> update (Page.ModalsMsg (Modals.FileOpened "s1" "web/cart.go" Nothing))
                    |> update (Page.ModalsMsg (Modals.FileLoaded "s1" "web/cart.go" (Ok (FileContent.FileShown "x"))))
                    |> update Page.EscapePressed
                    |> Expect.all
                        [ focusOf >> Expect.equal (Just "c1")
                        , viewing >> Query.has [ cardId "c1" ]
                        ]
        , test "with the report box and the panel both open, it closes the report box first" <|
            \_ ->
                opened
                    |> update (Page.ModalsMsg (Modals.FileLoaded "s1" "web/cart.go" (Ok (FileContent.FileShown "x"))))
                    |> update (Page.ReporterMsg Reporter.ReportOpened)
                    |> update Page.EscapePressed
                    |> viewing
                    |> Expect.all
                        [ Query.hasNot [ Test.Html.Selector.id "report-box" ]
                        , Query.has [ dataPiece "file-panel" ]
                        ]
        , test "a second Escape then closes the file panel" <|
            \_ ->
                opened
                    |> update (Page.ReporterMsg Reporter.ReportOpened)
                    |> update Page.EscapePressed
                    |> update Page.EscapePressed
                    |> viewing
                    |> Expect.all
                        [ Query.hasNot [ Test.Html.Selector.id "report-box" ]
                        , Query.hasNot [ dataPiece "file-panel" ]
                        ]
        ]


persistence : Test
persistence =
    describe "the file panel in a report"
        [ test "encodeModel and modelDecoder bring back a loading panel" <|
            \_ ->
                roundTripView opened
                    |> Query.find [ dataPiece "file-panel" ]
                    |> Expect.all
                        [ Query.has [ dataState "loading" ]
                        , Query.find [ dataPart "path" ] >> Query.has [ exactText "web/cart.go" ]
                        ]
        , test "encodeModel and modelDecoder bring back a shown panel with its text" <|
            \_ ->
                roundTripView (opened |> update (Page.ModalsMsg (Modals.FileLoaded "s1" "web/cart.go" (Ok (FileContent.FileShown "package cart\n")))))
                    |> Query.find [ dataPiece "file-panel" ]
                    |> Expect.all
                        [ Query.has [ dataState "shown" ]
                        , Query.find [ dataPart "text" ] >> Query.has [ text "package cart\n" ]
                        ]
        , test "encodeModel and modelDecoder bring back a shown panel with its image" <|
            \_ ->
                roundTripView (opened |> update (Page.ModalsMsg (Modals.FileLoaded "s1" "web/cart.go" (Ok (FileContent.FileImage "image/png" "iVBORw0KGgo=")))))
                    |> Query.find [ dataPiece "file-panel" ]
                    |> Expect.all
                        [ Query.has [ dataState "shown" ]
                        , Query.find [ dataPart "image" ] >> Query.has [ attribute (Html.Attributes.src "data:image/png;base64,iVBORw0KGgo=") ]
                        ]
        , test "the opening and the arrival of an image show the image" <|
            \_ ->
                Main.restore
                    [ Page.ModalsMsg (Modals.FileOpened "s1" "web/shot.png" Nothing), Page.ModalsMsg (Modals.FileLoaded "s1" "web/shot.png" (Ok (FileContent.FileImage "image/png" "iVBORw0KGgo="))) ]
                    withBoard
                    |> viewing
                    |> Query.find [ dataPiece "file-panel" ]
                    |> Expect.all
                        [ Query.has [ dataState "shown" ]
                        , Query.find [ dataPart "image" ] >> Query.has [ attribute (Html.Attributes.src "data:image/png;base64,iVBORw0KGgo=") ]
                        ]
        , test "encodeModel and modelDecoder bring back an error panel with its text" <|
            \_ ->
                roundTripView (opened |> update (Page.ModalsMsg (Modals.FileLoaded "s1" "web/cart.go" (Err "web/cart.go is not text"))))
                    |> Query.find [ dataPiece "file-panel" ]
                    |> Expect.all
                        [ Query.has [ dataState "error" ]
                        , Query.find [ dataPart "error" ] >> Query.has [ exactText "web/cart.go is not text" ]
                        ]
        , test "encodeModel and modelDecoder bring back the marked line of a shown panel" <|
            \_ ->
                roundTripView (openedAt (Just 3) |> update (Page.ModalsMsg (Modals.FileLoaded "s1" "web/cart.go" (Ok (FileContent.FileShown cartText)))))
                    |> Query.find [ dataPiece "file-panel" ]
                    |> Query.findAll [ marked ]
                    |> Expect.all
                        [ Query.count (Expect.equal 1)
                        , Query.index 0 >> Query.has [ lineNo 3 ]
                        ]
        , test "a panel encoded with no line key decodes with no line marked" <|
            \_ ->
                Page.encodeModel (openedAt (Just 3) |> update (Page.ModalsMsg (Modals.FileLoaded "s1" "web/cart.go" (Ok (FileContent.FileShown cartText)))))
                    |> withoutLineKey
                    |> Result.andThen (Decode.decodeValue Page.modelDecoder)
                    |> Result.map (viewing >> Query.findAll [ marked ] >> Query.count (Expect.equal 0))
                    |> Result.withDefault (Expect.fail "a panel without a line key did not decode")
        , test "an opening at a line and its arrival mark the line" <|
            \_ ->
                Main.restore
                    [ Page.ModalsMsg (Modals.FileOpened "s1" "web/cart.go" (Just 3)), Page.ModalsMsg (Modals.FileLoaded "s1" "web/cart.go" (Ok (FileContent.FileShown cartText))) ]
                    withBoard
                    |> viewing
                    |> Query.findAll [ marked ]
                    |> Query.count (Expect.equal 1)
        , test "a model saved before images existed, whose shown panel keeps its text as text, still restores" <|
            \_ ->
                Page.encodeModel opened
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
                    |> Result.andThen (Decode.decodeValue Page.modelDecoder)
                    |> Result.map (viewing >> Query.find [ dataPiece "file-panel" ])
                    |> Result.map
                        (Expect.all
                            [ Query.has [ dataState "shown" ]
                            , Query.find [ dataPart "text" ] >> Query.has [ text "package cart\n" ]
                            ]
                        )
                    |> Result.withDefault (Expect.fail "a model with the old shown panel did not decode")
        , test "a model with no panel decodes with no panel" <|
            \_ -> roundTripView withBoard |> Query.hasNot [ dataPiece "file-panel" ]
        , test "a model whose JSON has no file key decodes with no file panel" <|
            \_ ->
                Page.encodeModel withBoard
                    |> Decode.decodeValue (Decode.keyValuePairs Decode.value)
                    |> Result.map (List.filter (\( key, _ ) -> key /= "file") >> Encode.object)
                    |> Result.andThen (Decode.decodeValue Page.modelDecoder)
                    |> Result.map (viewing >> Query.hasNot [ dataPiece "file-panel" ])
                    |> Result.withDefault (Expect.fail "a model without a file key did not decode")
        , test "a model with no panel encodes the file as null" <|
            \_ ->
                Page.encodeModel withBoard
                    |> Decode.decodeValue (Decode.field "file" (Decode.null "closed"))
                    |> Expect.equal (Ok "closed")
        , test "the opening and the arrival show the open panel" <|
            \_ ->
                Main.restore
                    [ Page.ModalsMsg (Modals.FileOpened "s1" "web/cart.go" Nothing), Page.ModalsMsg (Modals.FileLoaded "s1" "web/cart.go" (Ok (FileContent.FileShown "package cart"))) ]
                    withBoard
                    |> viewing
                    |> Query.find [ dataPiece "file-panel" ]
                    |> Expect.all
                        [ Query.has [ dataState "shown" ]
                        , Query.find [ dataPart "text" ] >> Query.has [ text "package cart" ]
                        ]
        , test "an opening, an arrival and a close leave no panel" <|
            \_ ->
                Main.restore
                    [ Page.ModalsMsg (Modals.FileOpened "s1" "web/cart.go" Nothing), Page.ModalsMsg (Modals.FileLoaded "s1" "web/cart.go" (Ok (FileContent.FileShown "x"))), Page.ModalsMsg Modals.FileClosed ]
                    withBoard
                    |> viewing
                    |> Query.hasNot [ dataPiece "file-panel" ]
        , test "the messages of an opening are kept in the history" <|
            \_ ->
                opened
                    |> update (Page.ModalsMsg (Modals.FileLoaded "s1" "web/cart.go" (Ok (FileContent.FileShown "x"))))
                    |> update Page.EscapePressed
                    |> Page.messages
                    |> List.drop 1
                    |> Expect.equal [ "FileOpened", "FileLoaded", "EscapePressed" ]
        ]


reportPage : Test
reportPage =
    describe "an image in the report page"
        [ test "only the image still open is carried, and a report restores it" <|
            \_ ->
                let
                    page : Encode.Value
                    page =
                        withBoard
                            |> viewedImage "web/a.png" "AAAA"
                            |> closeThen (viewedImage "web/b.png" "BBBB")
                            |> TestPage.filedPage { x = 0, y = 0 }
                in
                ( Encode.encode 0 page, Decode.decodeValue Page.reportDecoder page )
                    |> Expect.all
                        [ Tuple.first >> String.contains "BBBB" >> Expect.equal True
                        , Tuple.first >> String.contains "AAAA" >> Expect.equal False
                        , Tuple.second
                            >> Result.map
                                (\report ->
                                    update (Page.ReportLoaded (Ok report)) withBoard
                                        |> viewing
                                        |> Query.find [ dataPiece "file-panel" ]
                                        |> Query.find [ dataPart "image" ]
                                        |> Query.has [ attribute (Html.Attributes.src "data:image/png;base64,BBBB") ]
                                )
                            >> Result.withDefault (Expect.fail "the report did not decode")
                        ]
        , test "a closed image leaves no data in the page" <|
            \_ ->
                withBoard
                    |> viewedImage "web/a.png" "AAAA"
                    |> update (Page.ModalsMsg Modals.FileClosed)
                    |> pageText
                    |> String.contains "AAAA"
                    |> Expect.equal False
        , test "each further closed view of the same image adds under a kilobyte" <|
            \_ ->
                let
                    sizeAfter : Int -> Int
                    sizeAfter views =
                        List.foldl (\_ m -> viewedClosed (String.repeat 100000 "A") m) withBoard (List.range 1 views)
                            |> pageText
                            |> String.length
                in
                Expect.lessThan (19 * 1024) (sizeAfter 20 - sizeAfter 1)
        ]


pageText : Page.Model -> String
pageText =
    TestPage.filedPage { x = 0, y = 0 } >> Encode.encode 0


viewedImage : String -> String -> Page.Model -> Page.Model
viewedImage path data m =
    m
        |> update (Page.ModalsMsg (Modals.FileOpened "s1" path Nothing))
        |> update (Page.ModalsMsg (Modals.FileLoaded "s1" path (Ok (FileContent.FileImage "image/png" data))))


viewedClosed : String -> Page.Model -> Page.Model
viewedClosed data m =
    viewedImage "web/a.png" data m |> update (Page.ModalsMsg Modals.FileClosed)


closeThen : (Page.Model -> Page.Model) -> Page.Model -> Page.Model
closeThen next m =
    update (Page.ModalsMsg Modals.FileClosed) m |> next


linking : Snapshot.Snapshot
linking =
    { emptyBoard
        | prefixes = [ "sh" ]
        , sessions =
            [ { emptySession
                | session = "s1"
                , project = "/work/shop"
                , cards =
                    [ { card
                        | id = "c1"
                        , briefing = "the cart, see docs/a.md"
                        , briefingDoc = RichText.fromText "the cart, see docs/a.md"
                        , question = "Does web/cart.go:3 keep carts? README.md says so."
                      }
                    ]
              }
            , { emptySession
                | session = "s2"
                , project = "/work/blog"
                , cards = [ { card | id = "c2", source = "story-2", briefing = "the blog", briefingDoc = RichText.fromText "the blog", question = "Read posts/a.md and /work/shop/b.md" } ]
              }
            ]
    }


absoluteBoard : Snapshot.Snapshot
absoluteBoard =
    { emptyBoard
        | prefixes = [ "sh" ]
        , sessions =
            [ { emptySession
                | session = "s1"
                , project = "/work/shop"
                , cards = [ { card | id = "c1", question = "See /work/shop/web/cart.go:3" } ]
              }
            ]
    }


withBoard : Page.Model
withBoard =
    update (TestPage.boardLoaded linking) (Main.init { flags | page = "page-1" } |> Tuple.first)


opened : Page.Model
opened =
    openedAt Nothing


panelAt : Maybe Int -> Maybe Modals.FileModal
panelAt line =
    Just { session = "s1", path = "web/cart.go", content = FileContent.FileLoading, line = line }


openedAt : Maybe Int -> Page.Model
openedAt line =
    update (Page.ModalsMsg (Modals.FileOpened "s1" "web/cart.go" line)) withBoard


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


roundTripView : Page.Model -> Query.Single Page.Msg
roundTripView m =
    Decode.decodeValue Page.modelDecoder (Page.encodeModel m)
        |> Result.withDefault TestPage.fresh
        |> viewing


focusOf : Page.Model -> Maybe String
focusOf m =
    Page.encodeModel m
        |> Decode.decodeValue (Decode.field "focused" (Decode.nullable Decode.string))
        |> Result.withDefault (Just "undecodable")


cardId : String -> Test.Html.Selector.Selector
cardId name =
    Test.Html.Selector.id ("card-" ++ name)
