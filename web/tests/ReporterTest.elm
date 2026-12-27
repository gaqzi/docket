module ReporterTest exposing (suite)

import Api
import Board
import Dict
import Expect
import Fixtures exposing (cardWithDetail, fresh)
import Html.Attributes
import Http
import Json.Decode as Decode
import Json.Encode as Encode
import Main
import Outbox
import RecordShape
import RichText
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, exactText, id, tag, text)
import Time


suite : Test
suite =
    describe "the reporter and the restore"
        [ describe "the Report button"
            [ test "an empty board shows it" <|
                \_ -> viewing fresh |> Query.has [ id "report-button", text "Report" ]
            , test "a restoring page shows it and no board" <|
                \_ ->
                    viewing restoring
                        |> Expect.all
                            [ Query.has [ id "report-button", text "Report" ]
                            , Query.hasNot [ id "card-c1" ]
                            ]
            , test "a failed restore shows it" <|
                \_ ->
                    viewing (update (Main.ReportLoaded (Err "No report r9")) restoring)
                        |> Query.has [ id "report-button" ]
            , test "tapping it produces ReportOpened" <|
                \_ ->
                    viewing fresh
                        |> Query.find [ id "report-button" ]
                        |> Event.simulate Event.click
                        |> Event.expect Main.ReportOpened
            ]
        , describe "the box"
            [ test "it is closed at first" <|
                \_ -> viewing fresh |> Query.hasNot [ id "report-box" ]
            , test "ReportOpened shows a text field, a multiple file input, File and Cancel" <|
                \_ ->
                    viewing (update Main.ReportOpened fresh)
                        |> Query.find [ id "report-box" ]
                        |> Expect.all
                            [ Query.has [ tag "textarea", id "report-text" ]
                            , Query.has [ tag "input", id "report-files", attribute (Html.Attributes.type_ "file"), attribute (Html.Attributes.multiple True) ]
                            , Query.has [ tag "button", id "report-send", text "File" ]
                            , Query.has [ tag "button", id "report-cancel", text "Cancel" ]
                            , Query.hasNot [ id "report-error" ]
                            ]
            , test "ReportOpened leaves typed answers and open details as they were" <|
                \_ ->
                    withTypedAndDetail
                        |> update Main.ReportOpened
                        |> viewing
                        |> Expect.all
                            [ Query.has [ id "report-box" ]
                            , Query.find [ id "card-c1" ] >> Query.find [ tag "textarea" ] >> Query.has [ attribute (Html.Attributes.value "maybe 80") ]
                            , Query.find [ tag "details" ] >> Query.has [ attribute (Html.Attributes.attribute "open" "") ]
                            ]
            , test "ReportClosed closes the box and leaves typed answers and open details as they were" <|
                \_ ->
                    withTypedAndDetail
                        |> update Main.ReportOpened
                        |> update Main.ReportClosed
                        |> viewing
                        |> Expect.all
                            [ Query.hasNot [ id "report-box" ]
                            , Query.find [ id "card-c1" ] >> Query.find [ tag "textarea" ] >> Query.has [ attribute (Html.Attributes.value "maybe 80") ]
                            , Query.find [ tag "details" ] >> Query.has [ attribute (Html.Attributes.attribute "open" "") ]
                            ]
            , test "typing shows the text in the field" <|
                \_ ->
                    update Main.ReportOpened fresh
                        |> update (Main.ReportTyped "too small")
                        |> viewing
                        |> Query.find [ id "report-text" ]
                        |> Query.has [ attribute (Html.Attributes.value "too small") ]
            , test "a whole board with a higher seq, as after a new log file, keeps the typed text" <|
                \_ ->
                    fresh
                        |> update (Main.BoardLoaded Nothing (Ok (shopBoard 1 [ sentCard ])))
                        |> update Main.ReportOpened
                        |> update (Main.ReportTyped "x")
                        |> update (Main.BoardLoaded Nothing (Ok (shopBoard 2 [ openCard ])))
                        |> viewing
                        |> Expect.all
                            [ Query.has [ id "card-c2" ]
                            , Query.find [ id "report-text" ] >> Query.has [ attribute (Html.Attributes.value "x") ]
                            ]
            , test "closing and opening again drops the typed text" <|
                \_ ->
                    update Main.ReportOpened fresh
                        |> update (Main.ReportTyped "never mind")
                        |> update Main.ReportClosed
                        |> update Main.ReportOpened
                        |> viewing
                        |> Query.find [ id "report-text" ]
                        |> Query.has [ attribute (Html.Attributes.value "") ]
            , test "closing after typing closes the box, drops the text and issues no command" <|
                \_ ->
                    let
                        ( closed, cmd ) =
                            update Main.ReportOpened fresh
                                |> update (Main.ReportTyped "never mind")
                                |> Main.update Main.ReportClosed
                    in
                    Expect.all
                        [ \_ -> Expect.equal Cmd.none cmd
                        , \_ -> Main.encodeModel closed |> Expect.equal (Main.encodeModel fresh)
                        , \_ -> viewing closed |> Query.hasNot [ id "report-box" ]
                        , \_ -> update Main.ReportOpened closed |> viewing |> Query.find [ id "report-text" ] |> Query.has [ attribute (Html.Attributes.value "") ]
                        ]
                        ()
            , test "typing in the field produces ReportTyped" <|
                \_ ->
                    viewing (update Main.ReportOpened fresh)
                        |> Query.find [ id "report-text" ]
                        |> Event.simulate (Event.input "too small")
                        |> Event.expect (Main.ReportTyped "too small")
            , test "pressing File produces ReportSubmitted" <|
                \_ ->
                    viewing (update Main.ReportOpened fresh)
                        |> Query.find [ id "report-send" ]
                        |> Event.simulate Event.click
                        |> Event.expect Main.ReportSubmitted
            , test "pressing Cancel produces ReportClosed" <|
                \_ ->
                    viewing (update Main.ReportOpened fresh)
                        |> Query.find [ id "report-cancel" ]
                        |> Event.simulate Event.click
                        |> Event.expect Main.ReportClosed
            , test "Enter in the text field produces ReportSubmitted" <|
                \_ ->
                    viewing (update Main.ReportOpened fresh)
                        |> Query.find [ id "report-text" ]
                        |> Event.simulate (keydown "Enter" False)
                        |> Event.expect Main.ReportSubmitted
            , test "Shift+Enter in the text field produces nothing" <|
                \_ ->
                    viewing (update Main.ReportOpened fresh)
                        |> Query.find [ id "report-text" ]
                        |> Event.simulate (keydown "Enter" True)
                        |> Event.toResult
                        |> Result.toMaybe
                        |> Expect.equal Nothing
            ]
        , describe "filing"
            [ test "blank text and no file does nothing: no request, no command, the box stays" <|
                \_ ->
                    let
                        blank : Main.Model
                        blank =
                            update Main.ReportOpened fresh |> update (Main.ReportTyped "   ")
                    in
                    Expect.all
                        [ \m -> Main.requestsFor m Main.ReportSubmitted |> Expect.equal []
                        , \m -> Main.update Main.ReportSubmitted m |> Tuple.second |> Expect.equal Cmd.none
                        , \m -> Main.update Main.ReportSubmitted m |> Tuple.first |> Main.encodeModel |> Expect.equal (Main.encodeModel m)
                        , \m ->
                            Main.update Main.ReportSubmitted m
                                |> Tuple.first
                                |> viewing
                                |> Query.find [ id "report-text" ]
                                |> Query.has [ attribute (Html.Attributes.value "   ") ]
                        , \m -> viewing m |> Query.has [ id "report-box" ]
                        ]
                        blank
            , test "text starts the filing and keeps the box open" <|
                \_ ->
                    let
                        ( after, cmd ) =
                            update Main.ReportOpened fresh
                                |> update (Main.ReportTyped "too small")
                                |> Main.update Main.ReportSubmitted
                    in
                    Expect.all
                        [ \_ -> Expect.notEqual Cmd.none cmd
                        , \_ -> viewing after |> Query.has [ id "report-box" ]
                        ]
                        ()
            , test "there is no notice until something sets one" <|
                \_ -> viewing fresh |> Query.hasNot [ id "report-notice" ]
            ]
        , describe "Enter in the box on a phone"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            Fixtures.phone
                                |> update Main.ReportOpened
                                |> onReportBox (Event.input "The total is off.")
                                |> (\m -> List.foldl onReportBox m row.since)
                                |> enterInReportBox row.shiftKey
                                |> Expect.equal row.want
                )
                [ { name = "Enter with the Shift the phone turned on by itself files the report"
                  , since = []
                  , shiftKey = True
                  , want = { filed = Just "The total is off.", box = Just "The total is off." }
                  }
                , { name = "a tap on Shift then Enter files nothing and makes a new line"
                  , since = [ Fixtures.keyDown "Shift" True, Fixtures.keyUp "Shift" ]
                  , shiftKey = True
                  , want = { filed = Nothing, box = Just "The total is off.\n" }
                  }
                , { name = "a letter typed after a tap on Shift lets Enter file again"
                  , since = [ Fixtures.keyDown "Shift" True, Fixtures.keyUp "Shift", Event.input "The total is off.S" ]
                  , shiftKey = True
                  , want = { filed = Just "The total is off.S", box = Just "The total is off.S" }
                  }
                ]
            )
        , describe "keyDecoder"
            [ test "~ outside a field opens the reporter" <|
                \_ -> key "~" "BODY" False |> Expect.equal (Ok Main.ReportOpened)
            , test "~ in an INPUT fails" <|
                \_ -> key "~" "INPUT" False |> Result.toMaybe |> Expect.equal Nothing
            , test "~ in a TEXTAREA fails" <|
                \_ -> key "~" "TEXTAREA" False |> Result.toMaybe |> Expect.equal Nothing
            , test "~ in a content-editable element fails" <|
                \_ -> key "~" "DIV" True |> Result.toMaybe |> Expect.equal Nothing
            , test "Escape decodes to EscapePressed" <|
                \_ -> key "Escape" "BODY" False |> Expect.equal (Ok Main.EscapePressed)
            , test "Escape inside the reporter's text field decodes to EscapePressed" <|
                \_ -> key "Escape" "TEXTAREA" False |> Expect.equal (Ok Main.EscapePressed)
            , describe "Escape with a modifier held decodes to EscapePressed"
                (List.concatMap
                    (\( modName, mods ) ->
                        [ test (modName ++ " outside a field") <|
                            \_ -> keyWith "Escape" "Escape" "BODY" False mods |> Expect.equal (Ok Main.EscapePressed)
                        , test (modName ++ " inside the reporter's text field") <|
                            \_ -> keyWith "Escape" "Escape" "TEXTAREA" False mods |> Expect.equal (Ok Main.EscapePressed)
                        ]
                    )
                    [ ( "Ctrl", { noMods | ctrl = True } )
                    , ( "Meta", { noMods | meta = True } )
                    , ( "Alt", { noMods | alt = True } )
                    ]
                )
            , test "any other key fails" <|
                \_ -> key "a" "BODY" False |> Result.toMaybe |> Expect.equal Nothing
            , test "opens on the Backquote key whatever character it types, as § does" <|
                \_ -> keyWith "§" "Backquote" "BODY" False noMods |> Expect.equal (Ok Main.ReportOpened)
            , test "opens on the Backquote key typing a backtick" <|
                \_ -> keyWith "`" "Backquote" "BODY" False noMods |> Expect.equal (Ok Main.ReportOpened)
            , test "opens on the Backquote key typing a dead key" <|
                \_ -> keyWith "Dead" "Backquote" "BODY" False noMods |> Expect.equal (Ok Main.ReportOpened)
            , test "opens on the Backquote key typing ½" <|
                \_ -> keyWith "½" "Backquote" "BODY" False noMods |> Expect.equal (Ok Main.ReportOpened)
            , test "opens on the Backquote key typing |" <|
                \_ -> keyWith "|" "Backquote" "BODY" False noMods |> Expect.equal (Ok Main.ReportOpened)
            , test "opens on the Backquote key typing ~ with Shift" <|
                \_ -> keyWith "~" "Backquote" "BODY" False { noMods | shift = True } |> Expect.equal (Ok Main.ReportOpened)
            , test "opens on ~ typed by another key" <|
                \_ -> keyWith "~" "Digit1" "BODY" False noMods |> Expect.equal (Ok Main.ReportOpened)
            , test "does not open on the Backquote key in an INPUT" <|
                \_ -> keyWith "§" "Backquote" "INPUT" False noMods |> Result.toMaybe |> Expect.equal Nothing
            , test "does not open on the Backquote key in a TEXTAREA" <|
                \_ -> keyWith "§" "Backquote" "TEXTAREA" False noMods |> Result.toMaybe |> Expect.equal Nothing
            , test "does not open on the Backquote key in a contenteditable" <|
                \_ -> keyWith "§" "Backquote" "DIV" True noMods |> Result.toMaybe |> Expect.equal Nothing
            , test "opens on the Backquote key with Ctrl and Alt held" <|
                \_ -> keyWith "§" "Backquote" "BODY" False { noMods | ctrl = True, alt = True } |> Expect.equal (Ok Main.ReportOpened)
            , test "opens on the Backquote key with Shift, Ctrl, Alt and Meta all held" <|
                \_ -> keyWith "§" "Backquote" "BODY" False { shift = True, ctrl = True, alt = True, meta = True } |> Expect.equal (Ok Main.ReportOpened)
            , test "? outside a field decodes to KeyListToggled" <|
                \_ -> keyIn fresh (keyJson "?" "BODY" False { noMods | shift = True } False) |> Expect.equal (Ok Main.KeyListToggled)
            , test "? typed without Shift decodes to KeyListToggled" <|
                \_ -> keyIn fresh (keyJson "?" "BODY" False noMods False) |> Expect.equal (Ok Main.KeyListToggled)
            , test "? in an INPUT fails" <|
                \_ -> keyIn fresh (keyJson "?" "INPUT" False noMods False) |> Result.toMaybe |> Expect.equal Nothing
            , test "? in a TEXTAREA fails" <|
                \_ -> keyIn fresh (keyJson "?" "TEXTAREA" False noMods False) |> Result.toMaybe |> Expect.equal Nothing
            , test "? in a content-editable element fails" <|
                \_ -> keyIn fresh (keyJson "?" "DIV" True noMods False) |> Result.toMaybe |> Expect.equal Nothing
            , test "? with Ctrl held fails" <|
                \_ -> keyIn fresh (keyJson "?" "BODY" False { noMods | ctrl = True } False) |> Result.toMaybe |> Expect.equal Nothing
            , test "? with Meta held fails" <|
                \_ -> keyIn fresh (keyJson "?" "BODY" False { noMods | meta = True } False) |> Result.toMaybe |> Expect.equal Nothing
            , test "? with Alt held fails" <|
                \_ -> keyIn fresh (keyJson "?" "BODY" False { noMods | alt = True } False) |> Result.toMaybe |> Expect.equal Nothing
            , test "? on an auto-repeat fails, so holding it opens the list once" <|
                \_ -> keyIn fresh (keyJson "?" "BODY" False noMods True) |> Result.toMaybe |> Expect.equal Nothing
            , test "? decodes on a board with a focused card" <|
                \_ -> keyIn focusedBoard (keyJson "?" "BODY" False noMods False) |> Expect.equal (Ok Main.KeyListToggled)
            , test "Escape with no typing decodes to EscapePressed" <|
                \_ -> keyIn focusedBoard (keyJson "Escape" "BODY" False noMods False) |> Expect.equal (Ok Main.EscapePressed)
            , test "Escape while an answer field has the cursor fails, since the card's Escape only leaves the field" <|
                \_ -> keyIn typingBoard (keyJson "Escape" "TEXTAREA" False noMods False) |> Result.toMaybe |> Expect.equal Nothing
            , test "Escape while an answer field has the cursor fails with a bead open too, so the bead stays" <|
                \_ -> keyIn (typingBoard |> update (Main.BeadOpened "sh-12" "/work/shop")) (keyJson "Escape" "TEXTAREA" False noMods False) |> Result.toMaybe |> Expect.equal Nothing
            , test "Escape in the reporter's text field decodes to EscapePressed even with an answer field's typing set" <|
                \_ -> keyIn typingWithReporter (keyJson "Escape" "TEXTAREA" False noMods False) |> Expect.equal (Ok Main.EscapePressed)
            , test "~ keeps opening the reporter on a board with a typing-free focused card" <|
                \_ -> keyIn focusedBoard (keyJson "~" "BODY" False noMods False) |> Expect.equal (Ok Main.ReportOpened)
            , test "the Backquote key keeps opening the reporter on a board with a focused card" <|
                \_ -> keyIn focusedBoard (keyJsonCode "§" "Backquote" "BODY" False noMods) |> Expect.equal (Ok Main.ReportOpened)
            ]
        , describe "messages" (List.map historyRow historyRows)
        , describe "restore"
            [ test "a live page that focused a card and typed in its field restores to the same focus and typing" <|
                \_ ->
                    let
                        live : Main.Model
                        live =
                            withTypedAndDetail
                                |> update (Main.CardFocused "c1")
                                |> update (Main.FieldFocused "c1")
                    in
                    Main.restore (Main.messages live) fresh
                        |> Main.encodeModel
                        |> Expect.equal (Main.encodeModel live)
            , test "a live page that left the field restores to focused without typing" <|
                \_ ->
                    let
                        live : Main.Model
                        live =
                            withTypedAndDetail
                                |> update (Main.FieldFocused "c1")
                                |> update (Main.FieldBlurred "c1")
                    in
                    Main.restore (Main.messages live) fresh
                        |> Expect.all
                            [ Main.encodeModel >> Expect.equal (Main.encodeModel live)
                            , viewing >> Query.find [ id "card-c1" ] >> Query.has [ attribute (Html.Attributes.attribute "data-place" "focused") ]
                            ]
            , test "loading a report replays the focus messages" <|
                \_ ->
                    update
                        (Main.ReportLoaded
                            (Ok
                                { messages =
                                    [ Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [], sessions = [ Fixtures.session [ cardWithDetail ] ], units = [] })
                                    , Main.CardFocused "c1"
                                    ]
                                , scroll = { x = 0, y = 0 }
                                , model = Nothing
                                }
                            )
                        )
                        restoring
                        |> viewing
                        |> Query.find [ id "card-c1" ]
                        |> Query.has [ attribute (Html.Attributes.attribute "data-place" "focused") ]
            , test "folding the live messages into a fresh page gives the live model's encoding" <|
                \_ ->
                    Main.restore (Main.messages withTypedAndDetail) fresh
                        |> Main.encodeModel
                        |> Expect.equal (Main.encodeModel withTypedAndDetail)
            , test "a live page that opened, typed in and closed the reporter restores to the same encoding" <|
                \_ ->
                    let
                        live : Main.Model
                        live =
                            withTypedAndDetail
                                |> update Main.ReportOpened
                                |> update (Main.ReportTyped "too small")
                                |> update Main.ReportClosed
                    in
                    Main.restore (Main.messages live) fresh
                        |> Main.encodeModel
                        |> Expect.equal (Main.encodeModel live)
            , test "the restored page shows the detail open and the typed text" <|
                \_ ->
                    Main.restore (Main.messages withTypedAndDetail) fresh
                        |> viewing
                        |> Expect.all
                            [ Query.find [ id "card-c1" ] >> Query.find [ tag "textarea" ] >> Query.has [ attribute (Html.Attributes.value "maybe 80") ]
                            , Query.find [ tag "details" ] >> Query.has [ attribute (Html.Attributes.attribute "open" "") ]
                            ]
            ]
        , describe "encodeModel"
            [ test "holds the page id, the board, the typed texts and the open details" <|
                \_ ->
                    Main.encodeModel withTypedAndDetail
                        |> Encode.encode 0
                        |> Expect.all
                            [ String.contains "page-1" >> Expect.equal True
                            , String.contains "Which port?" >> Expect.equal True
                            , String.contains "maybe 80" >> Expect.equal True
                            , String.contains "Today" >> Expect.equal True
                            ]
            , test "is exactly the page id, board, typed texts, open details, option details, focus, typing, the bead panel, the scroll flag, the key list and the report list" <|
                \_ ->
                    fresh
                        |> update (Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [], units = [], sessions = [] }))
                        |> update (Main.DetailToggled "c1" "Today" True)
                        |> update (Main.TypedChanged "c1" "maybe 80")
                        |> Main.encodeModel
                        |> Encode.encode 0
                        |> RecordShape.textShape
                        |> Expect.equal
                            (RecordShape.textShape
                                """{"page":"page-1","board":{"seq":1,"home":"","prefixes":[],"sessions":[],"units":[],"running":[],"reports":[]},"typed":{"c1":"maybe 80"},"open":[{"card":"c1","title":"Today"}],"optionDetails":{},"focused":null,"typing":null,"bead":null,"file":null,"scrollPending":false,"keyList":false,"reportList":false}"""
                            )
            , test "holds no bead panel until one is opened" <|
                \_ ->
                    fresh
                        |> Main.encodeModel
                        |> Decode.decodeValue (Decode.field "bead" (Decode.null "closed"))
                        |> Expect.equal (Ok "closed")
            , test "holds each card's shown option details as card id to option text" <|
                \_ ->
                    withTypedAndDetail
                        |> update (Main.OptionDetailsKeyed "c1" "9090")
                        |> Main.encodeModel
                        |> Encode.encode 0
                        |> String.contains "\"optionDetails\":{\"c1\":\"9090\"}"
                        |> Expect.equal True
            , test "modelDecoder reads back the shown option details" <|
                \_ ->
                    let
                        live : Main.Model
                        live =
                            withTypedAndDetail
                                |> update (Main.OptionDetailsKeyed "c1" "9090")
                    in
                    Decode.decodeValue Main.modelDecoder (Main.encodeModel live)
                        |> Result.map Main.encodeModel
                        |> Expect.equal (Ok (Main.encodeModel live))
            , test "the decoded model shows the option details box" <|
                \_ ->
                    withTypedAndDetail
                        |> update (Main.OptionDetailsKeyed "c1" "9090")
                        |> Main.encodeModel
                        |> Decode.decodeValue Main.modelDecoder
                        |> Result.map (viewing >> Query.has [ id "option-details-c1" ])
                        |> Result.withDefault (Expect.fail "the model did not decode")
            , test "modelDecoder reads back what encodeModel wrote" <|
                \_ ->
                    Decode.decodeValue Main.modelDecoder (Main.encodeModel withTypedAndDetail)
                        |> Result.map Main.encodeModel
                        |> Expect.equal (Ok (Main.encodeModel withTypedAndDetail))
            , test "holds the focused and typing card ids" <|
                \_ ->
                    withTypedAndDetail
                        |> update (Main.FieldFocused "c1")
                        |> Main.encodeModel
                        |> Encode.encode 0
                        |> Expect.all
                            [ String.contains "\"focused\":\"c1\"" >> Expect.equal True
                            , String.contains "\"typing\":\"c1\"" >> Expect.equal True
                            ]
            , test "modelDecoder reads back the focused and typing card ids" <|
                \_ ->
                    let
                        live : Main.Model
                        live =
                            withTypedAndDetail
                                |> update (Main.FieldFocused "c1")
                    in
                    Decode.decodeValue Main.modelDecoder (Main.encodeModel live)
                        |> Result.map Main.encodeModel
                        |> Expect.equal (Ok (Main.encodeModel live))
            , test "leaves out the reporter's state" <|
                \_ ->
                    update Main.ReportOpened withTypedAndDetail
                        |> update (Main.ReportTyped "too small")
                        |> Main.encodeModel
                        |> Expect.equal (Main.encodeModel withTypedAndDetail)
            , test "leaves out the message history" <|
                \_ ->
                    update (Main.Tick (Time.millisToPosix 5)) withTypedAndDetail
                        |> Main.encodeModel
                        |> Expect.equal (Main.encodeModel withTypedAndDetail)
            ]
        , describe "reportDecoder"
            [ test "reads messages and scroll and ignores the other fields" <|
                \_ ->
                    Decode.decodeString Main.reportDecoder
                        """{"id":"r1","text":"t","build":"b","attachments":[],"model":{},"messages":[{"type":"Started"}],"scroll":{"x":1.5,"y":20}}"""
                        |> Result.map (\r -> ( r.messages, r.scroll ))
                        |> Expect.equal (Ok ( [ Main.Started ], { x = 1.5, y = 20 } ))
            ]
        , describe "a report filed before the rename"
            [ test "restores a board whose card carries blocks as the card's briefing" <|
                \_ ->
                    Main.reportResult "r1" (Http.GoodStatus_ metadata200 """{"id":"r1","messages":[{"type":"BoardLoaded","board":{"seq":1,"sessions":[{"session":"s1","project":"/work/p","cards":[{"id":"c1","source":"story-1","question":"Which port?","options":["8080","9090"],"blocks":"the server story","recommendation":"Use 8080","why":"It is free.","details":[],"status":"open","answer":""}]}]}}],"scroll":{"x":0,"y":0}}""")
                        |> Result.map (\r -> update (Main.ReportLoaded (Ok r)) restoring)
                        |> Result.map viewing
                        |> Result.map (Query.has [ id "card-c1", text "story-1", text "the server story" ])
                        |> Result.withDefault (Expect.fail "expected the report to decode")
            ]
        , describe "reportResult"
            [ test "a 404 for r9 is No report r9" <|
                \_ ->
                    Main.reportResult "r9" (Http.BadStatus_ metadata404 """{"error":"No report r9"}""")
                        |> Expect.equal (Err "No report r9")
            , test "a good reply decodes the report's messages and scroll" <|
                \_ ->
                    Main.reportResult "r1" (Http.GoodStatus_ metadata200 """{"id":"r1","messages":[{"type":"Started"}],"scroll":{"x":1.5,"y":20}}""")
                        |> Expect.equal (Ok { messages = [ Main.Started ], scroll = { x = 1.5, y = 20 }, model = Nothing })
            ]
        , describe "boardResponse"
            [ test "a 304 is BoardUnchanged" <|
                \_ ->
                    Main.boardResponse (Http.BadStatus_ { metadata200 | statusCode = 304, statusText = "Not Modified" } "")
                        |> Expect.equal Main.BoardUnchanged
            , test "a 500 is a failed load with no tag" <|
                \_ ->
                    Main.boardResponse (Http.BadStatus_ { metadata200 | statusCode = 500, statusText = "Internal Server Error" } "")
                        |> Expect.equal (Main.BoardLoaded Nothing (Err (Http.BadStatus 500)))
            , test "a network error is a failed load with no tag" <|
                \_ ->
                    Main.boardResponse Http.NetworkError_
                        |> Expect.equal (Main.BoardLoaded Nothing (Err Http.NetworkError))
            , test "a timeout is a failed load with no tag" <|
                \_ ->
                    Main.boardResponse Http.Timeout_
                        |> Expect.equal (Main.BoardLoaded Nothing (Err Http.Timeout))
            , test "a 200 marked whole is the board loaded, with its etag header" <|
                \_ ->
                    Main.boardResponse (Http.GoodStatus_ { metadata200 | headers = Dict.fromList [ ( "etag", "\"a1b2c3d4e5f60718\"" ) ] } boardJson)
                        |> Expect.equal (Main.BoardLoaded (Just "\"a1b2c3d4e5f60718\"") (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [], units = [], sessions = [ Fixtures.session [ Fixtures.cardWithDetail ] ] }))
            , test "a 200 not marked whole is the changes, with its etag header" <|
                \_ ->
                    Main.boardResponse (Http.GoodStatus_ { metadata200 | headers = Dict.fromList [ ( "etag", "\"a1b2c3d4e5f60718\"" ) ] } changesJson)
                        |> Expect.equal (Main.BoardChanged (Just "\"a1b2c3d4e5f60718\"") changes)
            , test "changes whose etag is not a quoted 16 hex digit tag carry no tag" <|
                \_ ->
                    Main.boardResponse (Http.GoodStatus_ { metadata200 | headers = Dict.fromList [ ( "etag", "*" ) ] } changesJson)
                        |> Expect.equal (Main.BoardChanged Nothing changes)
            , test "a 200 whose etag is not a quoted 16 hex digit tag carries the board and no tag" <|
                \_ ->
                    Main.boardResponse (Http.GoodStatus_ { metadata200 | headers = Dict.fromList [ ( "etag", "*" ) ] } boardJson)
                        |> Expect.equal (Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [], units = [], sessions = [ Fixtures.session [ Fixtures.cardWithDetail ] ] }))
            , test "a 200 whose etag is 18 characters with a newline inside the quotes carries no tag" <|
                \_ ->
                    Main.boardResponse (Http.GoodStatus_ { metadata200 | headers = Dict.fromList [ ( "etag", "\"a1b2c3d4e5f6071\n\"" ) ] } boardJson)
                        |> Expect.equal (Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [], units = [], sessions = [ Fixtures.session [ Fixtures.cardWithDetail ] ] }))
            , test "a 200 whose etag is 18 characters of upper case hex carries no tag" <|
                \_ ->
                    Main.boardResponse (Http.GoodStatus_ { metadata200 | headers = Dict.fromList [ ( "etag", "\"A1B2C3D4E5F60718\"" ) ] } boardJson)
                        |> Expect.equal (Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [], units = [], sessions = [ Fixtures.session [ Fixtures.cardWithDetail ] ] }))
            ]
        , describe "restoring page"
            [ test "starting requests only the report fetch" <|
                \_ ->
                    Main.requestsFor restoring Main.Started
                        |> Expect.equal [ Api.reportFetchRequest "page-1" "r1" ]
            , test "a tick requests nothing" <|
                \_ ->
                    Main.requestsFor restoring (Main.Tick (Time.millisToPosix 0))
                        |> Expect.equal []
            , test "a loaded report restores its messages into the page" <|
                \_ ->
                    update (Main.ReportLoaded (Ok { messages = Main.messages withTypedAndDetail, scroll = { x = 0, y = 0 }, model = Nothing })) restoring
                        |> viewing
                        |> Expect.all
                            [ Query.has [ id "card-c1" ]
                            , Query.find [ tag "details" ] >> Query.has [ attribute (Html.Attributes.attribute "open" "") ]
                            , Query.find [ id "card-c1" ] >> Query.find [ tag "textarea" ] >> Query.has [ attribute (Html.Attributes.value "maybe 80") ]
                            ]
            , test "a report whose messages end with the reporter open and typed in restores with the box closed" <|
                \_ ->
                    let
                        recorded : List Main.Msg
                        recorded =
                            Main.messages withTypedAndDetail
                                ++ [ Main.ReportOpened
                                   , Main.ReportTyped "the suggested mark is easy to miss"
                                   , Main.ReportSubmitted
                                   ]
                    in
                    update (Main.ReportLoaded (Ok { messages = recorded, scroll = { x = 0, y = 0 }, model = Nothing })) restoring
                        |> viewing
                        |> Expect.all
                            [ Query.hasNot [ id "report-box" ]
                            , Query.has [ id "card-c1" ]
                            , Query.find [ id "card-c1" ] >> Query.find [ tag "textarea" ] >> Query.has [ attribute (Html.Attributes.value "maybe 80") ]
                            , Query.find [ tag "details" ] >> Query.has [ attribute (Html.Attributes.attribute "open" "") ]
                            ]
            , test "a key typed after restoring a saved model with 25 board loads keeps every message" <|
                \_ ->
                    let
                        filed : List Main.Msg
                        filed =
                            List.map load (List.range 1 25)

                        loaded : Main.Msg
                        loaded =
                            Main.ReportLoaded (Ok { messages = filed, scroll = { x = 0, y = 0 }, model = Just fresh })
                    in
                    restoring
                        |> update loaded
                        |> update (typed 1)
                        |> Main.messages
                        |> Expect.equal (filed ++ [ loaded, typed 1 ])
            , test "once the messages are folded the page polls the board again" <|
                \_ ->
                    update (Main.ReportLoaded (Ok { messages = [], scroll = { x = 0, y = 0 }, model = Nothing })) restoring
                        |> (\m -> Main.requestsFor m (Main.Tick (Time.millisToPosix 0)))
                        |> Expect.equal [ Api.boardRequest "page-1" 0 Nothing ]
            , test "actions still work on a restored page" <|
                \_ ->
                    let
                        restored : Main.Model
                        restored =
                            update (Main.ReportLoaded (Ok { messages = Main.messages withTypedAndDetail, scroll = { x = 0, y = 0 }, model = Nothing })) restoring
                    in
                    Expect.all
                        [ \m -> Main.requestsFor m (Main.AnswerPressed "c1" "8080") |> Expect.equal [ Api.answerRequest "page-1" "page-1:1" "c1" "8080" ]
                        ]
                        restored
            , test "a restored board's tag goes on the next poll" <|
                \_ ->
                    update (Main.ReportLoaded (Ok { messages = [ Main.BoardLoaded (Just "\"a1b2c3d4e5f60718\"") (Ok Fixtures.board) ], scroll = { x = 0, y = 0 }, model = Nothing })) restoring
                        |> (\m -> Main.requestsFor m (Main.Tick (Time.millisToPosix 0)))
                        |> Expect.equal [ Api.boardRequest "page-1" 1 (Just "\"a1b2c3d4e5f60718\"") ]
            , test "a report's changes replies are merged into its board, and the poll goes on from their seq" <|
                \_ ->
                    update (Main.ReportLoaded (Ok { messages = [ Main.BoardLoaded (Just "\"a1b2c3d4e5f60718\"") (Ok Fixtures.board), Main.BoardChanged (Just "\"b1b2c3d4e5f60718\"") changes ], scroll = { x = 0, y = 0 }, model = Nothing })) restoring
                        |> Expect.all
                            [ viewing >> Query.has [ id "card-c1" ]
                            , viewing >> Query.has [ id "card-c2" ]
                            , \m -> Main.requestsFor m (Main.Tick (Time.millisToPosix 0)) |> Expect.equal [ Api.boardRequest "page-1" 2 (Just "\"b1b2c3d4e5f60718\"") ]
                            ]
            , test "a report that could not be loaded shows its text as the notice" <|
                \_ ->
                    update (Main.ReportLoaded (Err "No report r1")) restoring
                        |> viewing
                        |> Query.find [ id "report-notice" ]
                        |> Query.has [ exactText "No report r1" ]
            , test "a report that could not be loaded goes on to the board and polls" <|
                \_ ->
                    let
                        failed : Main.Model
                        failed =
                            update (Main.ReportLoaded (Err "No report r1")) restoring
                    in
                    Expect.all
                        [ \m -> Main.requestsFor m Main.Started |> Expect.equal [ Api.boardRequest "page-1" 0 Nothing, Api.backlogRequest "page-1" ]
                        , \m -> Main.requestsFor m (Main.Tick (Time.millisToPosix 0)) |> Expect.equal [ Api.boardRequest "page-1" 0 Nothing ]
                        ]
                        failed
            ]
        , describe "cases no browser test runs"
            [ test "a report whose BoardLoaded has no tag field restores c1 as Answered with no notice" <|
                \_ ->
                    let
                        loaded : Result String Main.Report
                        loaded =
                            Main.reportResult "r1" (Http.GoodStatus_ metadata200 untaggedReportJson)
                    in
                    update (Main.ReportLoaded loaded) restoring
                        |> viewing
                        |> Expect.all
                            [ Query.find [ id "card-c1" ] >> Query.has [ text "Which port?" ]
                            , Query.find [ id "card-c1" ] >> Query.has [ text "Answered" ]
                            , Query.hasNot [ id "report-notice" ]
                            ]
            , test "a project folded while every card was sent is still folded when a report with a later card restores" <|
                \_ ->
                    let
                        live : Main.Model
                        live =
                            fresh
                                |> update (Main.TabOpened "work")
                                |> update (Main.BoardLoaded Nothing (Ok (shopBoard 1 [ sentCard ])))
                                |> update (Main.ProjectToggled "shop")
                                |> update (Main.BoardLoaded Nothing (Ok (shopBoard 2 [ sentCard, openCard ])))

                        loaded : Result String Main.Report
                        loaded =
                            Fixtures.filedPage { x = 0, y = 0 } live
                                |> Decode.decodeValue Main.reportDecoder
                                |> Result.mapError Decode.errorToString
                    in
                    update (Main.ReportLoaded loaded) restoring
                        |> Expect.all
                            [ update (Main.TabOpened "board") >> viewing >> Query.has [ id "card-c2" ]
                            , viewing
                                >> Query.find [ attribute (Html.Attributes.attribute "data-piece" "work-project") ]
                                >> Query.has [ attribute (Html.Attributes.attribute "data-state" "folded") ]
                            ]
            ]
        ]


{-| The event on the report box, which changes nothing when the box sends no
message.
-}
onReportBox : ( String, Encode.Value ) -> Main.Model -> Main.Model
onReportBox event m =
    Fixtures.onBox "report-text" event m
        |> Result.map (\msg -> update msg m)
        |> Result.withDefault m


{-| What a keydown of Enter in the report box does: the text filing would store,
and the box's text. An Enter the box sends nothing for is the browser's: it adds
a new line to the text.
-}
enterInReportBox : Bool -> Main.Model -> { filed : Maybe String, box : Maybe String }
enterInReportBox shift m =
    let
        boxOf : Main.Model -> Maybe String
        boxOf =
            .reporter >> Maybe.map .text
    in
    case Fixtures.onBox "report-text" (Fixtures.keyDown "Enter" shift) m of
        Ok Main.ReportSubmitted ->
            { filed =
                Main.reportStoreFor m (Main.ReportScrolled { x = 0, y = 0 })
                    |> List.head
                    |> Maybe.andThen (Decode.decodeValue (Decode.at [ "put", "text" ] Decode.string) >> Result.toMaybe)
            , box = boxOf m
            }

        _ ->
            { filed = Nothing
            , box = boxOf (onReportBox (Event.input (Maybe.withDefault "" (boxOf m) ++ "\n")) m)
            }


type alias HistoryRow =
    { name : String
    , sent : List Main.Msg
    , kept : List Main.Msg
    }


historyRow : HistoryRow -> Test
historyRow row =
    test row.name <|
        \_ ->
            List.foldl update fresh row.sent
                |> Main.messages
                |> Expect.equal row.kept


historyRows : List HistoryRow
historyRows =
    [ { name = "a fresh page has recorded nothing"
      , sent = []
      , kept = []
      }
    , { name = "every message is recorded, the reporter's and failed polls included, oldest first"
      , sent =
            [ Main.Started
            , load 1
            , load 2
            , failedLoad
            , Main.ReportOpened
            , Main.ReportTyped "x"
            , Main.ShiftPressed "report"
            , Main.ShiftReleased "report"
            , Main.DetailToggled "c1" "Today" True
            , Main.CardFocused "c1"
            , Main.ReportReplied "page-1:1" (Outbox.Filed "r1")
            , Main.NoOp
            ]
      , kept =
            [ Main.Started
            , load 1
            , load 2
            , failedLoad
            , Main.ReportOpened
            , Main.ReportTyped "x"
            , Main.ShiftPressed "report"
            , Main.ShiftReleased "report"
            , Main.DetailToggled "c1" "Today" True
            , Main.CardFocused "c1"
            , Main.ReportReplied "page-1:1" (Outbox.Filed "r1")
            , Main.NoOp
            ]
      }
    , { name = "Tick, BoardUnchanged, ReplyTimed and ReportDraggedOver are left out while the messages around them stay"
      , sent =
            [ Main.Started
            , load 1
            , Main.Tick (Time.millisToPosix 1)
            , Main.BoardUnchanged
            , Main.ReplyTimed (Time.millisToPosix 1)
            , Main.Tick (Time.millisToPosix 2)
            , Main.BoardUnchanged
            , Main.ReportDraggedOver
            , Main.ReportDraggedOver
            , Main.ReportTyped "x"
            , load 2
            ]
      , kept = [ Main.Started, load 1, Main.ReportTyped "x", load 2 ]
      }
    , { name = "a key typed after a load that draws a card drops nothing"
      , sent = [ load 1, typed 1, typed 2 ]
      , kept = [ load 1, typed 1, typed 2 ]
      }
    , { name = "a load that draws no card drops everything before it"
      , sent = [ load 1, typed 1, emptyLoad ]
      , kept = [ emptyLoad ]
      }
    , { name = "a load that draws a card after an empty one keeps the empty load and what follows"
      , sent = [ load 1, emptyLoad, typed 1, secondCardLoad ]
      , kept = [ emptyLoad, typed 1, secondCardLoad ]
      }
    , { name = "a failed load on a board with no card drops nothing"
      , sent = [ emptyLoad, typed 1, failedLoad ]
      , kept = [ emptyLoad, typed 1, failedLoad ]
      }
    , { name = "the 19th board load trims nothing"
      , sent = withKeys load 1 18 ++ [ load 19 ]
      , kept = withKeys load 1 18 ++ [ load 19 ]
      }
    , { name = "the 20th board load drops what comes before the 10th-newest"
      , sent = withKeys load 1 19 ++ [ load 20 ]
      , kept = withKeys load 11 19 ++ [ load 20 ]
      }
    , { name = "a key typed with 10 board loads kept drops nothing"
      , sent = withKeys load 11 20 ++ [ typed 21 ]
      , kept = withKeys load 11 20 ++ [ typed 21 ]
      }
    , { name = "a failed load does not count towards the 20 board loads"
      , sent = withKeys load 1 19 ++ [ failedLoad ]
      , kept = withKeys load 1 19 ++ [ failedLoad ]
      }
    , { name = "changes replies count towards the 20 board loads along with a whole board"
      , sent = [ load 1, typed 1 ] ++ withKeys changed 2 19 ++ [ changed 20 ]
      , kept = withKeys changed 11 19 ++ [ changed 20 ]
      }
    , { name = "changes that leave the board with no card drop everything before them"
      , sent = [ load 1, typed 1, emptyingChanges ]
      , kept = [ emptyingChanges ]
      }
    , { name = "changes carrying no open card, merged into a board that still draws one, drop nothing"
      , sent = [ load 1, typed 1, sentCardChanges ]
      , kept = [ load 1, typed 1, sentCardChanges ]
      }
    , { name = "a stale reply that would leave no card, on a board that draws one, drops nothing"
      , sent = [ load 1, typed 1, staleEmptyingChanges ]
      , kept = [ load 1, typed 1, staleEmptyingChanges ]
      }
    , { name = "a stale reply on a board with no card drops nothing"
      , sent = [ emptyLoad, typed 1, staleEmptyingChanges ]
      , kept = [ emptyLoad, typed 1, staleEmptyingChanges ]
      }
    , { name = "a stale reply counts towards the 20 board loads"
      , sent = withKeys load 1 18 ++ [ staleEmptyingChanges, load 19 ]
      , kept = withKeys load 11 18 ++ [ staleEmptyingChanges, load 19 ]
      }
    ]


{-| The nth whole-board load, which draws card c1.
-}
load : Int -> Main.Msg
load n =
    Main.BoardLoaded (Just ("B" ++ String.fromInt n)) (Ok Fixtures.board)


{-| The nth changes reply, after which the board still draws card c1.
-}
changed : Int -> Main.Msg
changed n =
    Main.BoardChanged (Just ("C" ++ String.fromInt n)) Fixtures.board


typed : Int -> Main.Msg
typed n =
    Main.TypedChanged "c1" ("T" ++ String.fromInt n)


{-| The board messages numbered first to last, each followed by its typed key.
-}
withKeys : (Int -> Main.Msg) -> Int -> Int -> List Main.Msg
withKeys board first last =
    List.concatMap (\n -> [ board n, typed n ]) (List.range first last)


emptyLoad : Main.Msg
emptyLoad =
    Main.BoardLoaded (Just "E1") (Ok (boardOfCard "c1" Board.Sent))


secondCardLoad : Main.Msg
secondCardLoad =
    Main.BoardLoaded (Just "B2") (Ok (boardOfCard "c2" Board.Open))


failedLoad : Main.Msg
failedLoad =
    Main.BoardLoaded Nothing (Err Http.NetworkError)


emptyingChanges : Main.Msg
emptyingChanges =
    Main.BoardChanged (Just "gone") (boardOfCard "c1" Board.Sent)


sentCardChanges : Main.Msg
sentCardChanges =
    Main.BoardChanged (Just "sent") (boardOfCard "c2" Board.Sent)


{-| A reply below the seq of every board here, which would leave no card if it
were merged.
-}
staleEmptyingChanges : Main.Msg
staleEmptyingChanges =
    let
        board : Board.Board
        board =
            boardOfCard "c1" Board.Sent
    in
    Main.BoardChanged (Just "stale") { board | seq = 0 }


boardOfCard : String -> Board.Status -> Board.Board
boardOfCard id status =
    let
        board : Board.Board
        board =
            Fixtures.board

        card : Board.Card
        card =
            Fixtures.card
    in
    { board | sessions = [ Fixtures.session [ { card | id = id, status = status } ] ] }


update : Main.Msg -> Main.Model -> Main.Model
update msg m =
    Main.update msg m |> Tuple.first


viewing : Main.Model -> Query.Single Main.Msg
viewing m =
    Main.view m |> Query.fromHtml


restoring : Main.Model
restoring =
    Main.init { page = "page-1", pageBuild = "build-1", pageCommit = "abc123", report = Just "r1", view = "board", unsent = Nothing, touch = False, connection = Fixtures.connection } |> Tuple.first


withTypedAndDetail : Main.Model
withTypedAndDetail =
    fresh
        |> update (Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [], units = [], sessions = [ Fixtures.session [ cardWithDetail ] ] }))
        |> update (Main.DetailToggled "c1" "Today" True)
        |> update (Main.TypedChanged "c1" "maybe 80")


keydown : String -> Bool -> ( String, Encode.Value )
keydown k shift =
    Event.custom "keydown"
        (Encode.object [ ( "key", Encode.string k ), ( "shiftKey", Encode.bool shift ) ])


key : String -> String -> Bool -> Result Decode.Error Main.Msg
key k tagName editable =
    Decode.decodeValue (Main.keyDecoder fresh)
        (Encode.object
            [ ( "key", Encode.string k )
            , ( "target"
              , Encode.object
                    [ ( "tagName", Encode.string tagName )
                    , ( "isContentEditable", Encode.bool editable )
                    ]
              )
            ]
        )


type alias Mods =
    { shift : Bool, ctrl : Bool, alt : Bool, meta : Bool }


noMods : Mods
noMods =
    { shift = False, ctrl = False, alt = False, meta = False }


keyWith : String -> String -> String -> Bool -> Mods -> Result Decode.Error Main.Msg
keyWith k code tagName editable mods =
    Decode.decodeValue (Main.keyDecoder fresh)
        (Encode.object
            [ ( "key", Encode.string k )
            , ( "code", Encode.string code )
            , ( "shiftKey", Encode.bool mods.shift )
            , ( "ctrlKey", Encode.bool mods.ctrl )
            , ( "altKey", Encode.bool mods.alt )
            , ( "metaKey", Encode.bool mods.meta )
            , ( "target"
              , Encode.object
                    [ ( "tagName", Encode.string tagName )
                    , ( "isContentEditable", Encode.bool editable )
                    ]
              )
            ]
        )


metadata404 : Http.Metadata
metadata404 =
    { url = "/api/reports/r9", statusCode = 404, statusText = "Not Found", headers = Dict.empty }


metadata200 : Http.Metadata
metadata200 =
    { url = "/api/reports/r1", statusCode = 200, statusText = "OK", headers = Dict.empty }


untaggedReportJson : String
untaggedReportJson =
    """{"id":"r1","messages":[{"type":"Started"},{"type":"BoardLoaded","board":{"seq":1,"units":[],"sessions":[{"session":"s1","project":"/work/p","cards":[{"id":"c1","source":"story-1","question":"Which port?","options":["8080","9090"],"blocks":"the report story","recommendation":"Use 8080","why":"It is free.","details":[],"status":"answered","answer":"8080"}]}]}},{"type":"Tick","millis":1000},{"type":"Tick","millis":2500}],"scroll":{"x":0,"y":0}}"""


sentCard : Board.Card
sentCard =
    let
        card : Board.Card
        card =
            Fixtures.card
    in
    { card | status = Board.Sent, answer = "8080" }


openCard : Board.Card
openCard =
    let
        card : Board.Card
        card =
            Fixtures.card
    in
    { card | id = "c2" }


shopBoard : Int -> List Board.Card -> Board.Board
shopBoard seq cards =
    { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = seq, home = "", running = [], prefixes = [], units = [ shopUnit ], sessions = [ Fixtures.session cards ] }


shopUnit : Board.Unit
shopUnit =
    { unit = "sh-1"
    , project = "shop"
    , title = "Checkout"
    , standing = "working"
    , step = ""
    , waitingOn = ""
    , until = ""
    , why = ""
    , stopped = False
    , branch = ""
    , land = ""
    , leftovers = []
    , session = ""
    , sessionName = ""
    , progress = Nothing
    }


boardJson : String
boardJson =
    """{"whole":true,"seq":1,"sessions":[{"session":"s1","project":"/work/p","cards":[{"id":"c1","source":"story-1","question":"Which port?","options":["8080","9090"],"blocks":"the server story; the docs carry on","recommendation":"Use 8080","why":"It is free on every machine.","details":[{"title":"Today","body":"We use 4747."}],"status":"open","answer":""}]}]}"""


{-| The reply that carries changes: one new card, at seq 2.
-}
changesJson : String
changesJson =
    """{"seq":2,"units":[],"prefixes":[],"sessions":[{"session":"s1","project":"/work/p","cards":[{"id":"c2","source":"story-1","question":"Which host?","options":["a","b"],"briefing":"b","recommendation":"a","why":"w","details":[],"status":"open","answer":""}]}]}"""


changes : Board.Board
changes =
    let
        card : Board.Card
        card =
            Fixtures.card
    in
    { notifications = Nothing
    , reports = []
    , schedulerOn = False
    , schedulerRuns = []
    , feed = []
    , undo = Nothing
    , seq = 2
    , home = ""
    , running = []
    , prefixes = []
    , units = []
    , sessions =
        [ Fixtures.session
            [ { card
                | id = "c2"
                , question = "Which host?"
                , options = [ "a", "b" ]
                , briefing = "b"
                , briefingDoc = RichText.fromText "b"
                , recommendation = "a"
                , why = "w"
                , whyDoc = RichText.fromText "w"
              }
            ]
        ]
    }


keyIn : Main.Model -> Encode.Value -> Result Decode.Error Main.Msg
keyIn m json =
    Decode.decodeValue (Main.keyDecoder m) json


keyJson : String -> String -> Bool -> Mods -> Bool -> Encode.Value
keyJson k tagName editable mods isRepeat =
    Encode.object
        [ ( "key", Encode.string k )
        , ( "shiftKey", Encode.bool mods.shift )
        , ( "ctrlKey", Encode.bool mods.ctrl )
        , ( "altKey", Encode.bool mods.alt )
        , ( "metaKey", Encode.bool mods.meta )
        , ( "repeat", Encode.bool isRepeat )
        , ( "target"
          , Encode.object
                [ ( "tagName", Encode.string tagName )
                , ( "isContentEditable", Encode.bool editable )
                ]
          )
        ]


keyJsonCode : String -> String -> String -> Bool -> Mods -> Encode.Value
keyJsonCode k code tagName editable mods =
    Encode.object
        [ ( "key", Encode.string k )
        , ( "code", Encode.string code )
        , ( "shiftKey", Encode.bool mods.shift )
        , ( "ctrlKey", Encode.bool mods.ctrl )
        , ( "altKey", Encode.bool mods.alt )
        , ( "metaKey", Encode.bool mods.meta )
        , ( "target"
          , Encode.object
                [ ( "tagName", Encode.string tagName )
                , ( "isContentEditable", Encode.bool editable )
                ]
          )
        ]


focusedBoard : Main.Model
focusedBoard =
    fresh
        |> update (Main.BoardLoaded Nothing (Ok Fixtures.board))
        |> update (Main.CardFocused "c1")


typingBoard : Main.Model
typingBoard =
    focusedBoard |> update (Main.FieldFocused "c1")


typingWithReporter : Main.Model
typingWithReporter =
    typingBoard |> update Main.ReportOpened
