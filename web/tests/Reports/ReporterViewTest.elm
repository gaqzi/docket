module Reports.ReporterViewTest exposing (suite)

import Expect
import Html
import Html.Attributes
import Json.Encode as Encode
import Reports.Reporter as Reporter
import State.Changes.UnsentReports as UnsentReports
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, class, exactText, id, tag, text)
import TestQuery exposing (dataPart, dataState)
import ViewFixtures exposing (keycapLabelled, keydown, keydownWith, noMods)


type Msg
    = TypedMsg String
    | SentMsg
    | OpenedMsg
    | FilesMsg (List UnsentReports.Attachment)
    | DraggedOverMsg
    | CancelledMsg


suite : Test
suite =
    describe "ReporterView"
        [ reportButtonSuite
        , reportBoxSuite
        ]


reportButtonSuite : Test
reportButtonSuite =
    describe "Piece.reportButton"
        [ test "it is the report-button button, data-piece report-button, data-state default, reading Report" <|
            \_ ->
                reportButton
                    |> Expect.all
                        [ Query.has
                            [ tag "button"
                            , id "report-button"
                            , attribute (Html.Attributes.attribute "data-piece" "report-button")
                            , attribute (Html.Attributes.attribute "data-state" "default")
                            , exactText "Report"
                            ]
                        ]
        , test "clicking it produces onOpen" <|
            \_ ->
                reportButton
                    |> Event.simulate Event.click
                    |> Event.expect OpenedMsg
        , test "the label is followed by the ~ keycap, of class k" <|
            \_ ->
                reportButton
                    |> Query.children []
                    |> Expect.all
                        [ Query.count (Expect.equal 2)
                        , Query.index 0 >> Query.has [ text "Report" ]
                        , Query.index 1 >> Query.has [ keycapLabelled "~", class "k" ]
                        ]
        ]


reportBoxSuite : Test
reportBoxSuite =
    describe "Piece.reportBox"
        [ test "it is the report-box div, data-piece report-box" <|
            \_ ->
                boxWith ""
                    |> Query.has
                        [ tag "div"
                        , id "report-box"
                        , attribute (Html.Attributes.attribute "data-piece" "report-box")
                        ]
        , test "with no text the state is empty" <|
            \_ ->
                boxWith ""
                    |> Query.has [ dataState "empty" ]
        , test "with text the state is with text" <|
            \_ ->
                boxWith "The Send button is hidden"
                    |> Query.has [ dataState "with text" ]
        , test "the text area holds the text" <|
            \_ ->
                boxWith "The Send button is hidden"
                    |> Query.find [ id "report-text" ]
                    |> Expect.all
                        [ Query.has [ tag "textarea", dataPart "text" ]
                        , Query.has [ attribute (Html.Attributes.value "The Send button is hidden") ]
                        ]
        , test "typing in the text area produces onType with the text" <|
            \_ ->
                boxWith ""
                    |> Query.find [ id "report-text" ]
                    |> Event.simulate (Event.input "too small")
                    |> Event.expect (TypedMsg "too small")
        , test "Enter in the text area produces onSubmit" <|
            \_ ->
                boxWith ""
                    |> Query.find [ id "report-text" ]
                    |> Event.simulate (keydown "Enter" False)
                    |> Event.expect SentMsg
        , test "Shift+Enter in the text area produces nothing" <|
            \_ ->
                boxWith ""
                    |> Query.find [ id "report-text" ]
                    |> Event.simulate (keydown "Enter" True)
                    |> Event.toResult
                    |> Result.toMaybe
                    |> Expect.equal Nothing
        , describe "Enter in the text area with a modifier"
            (List.map
                (\( modName, mods ) ->
                    test ("Ctrl, Meta or Alt submits: " ++ modName) <|
                        \_ ->
                            boxWith ""
                                |> Query.find [ id "report-text" ]
                                |> Event.simulate (keydownWith "Enter" mods)
                                |> Event.expect SentMsg
                )
                [ ( "Ctrl", { noMods | ctrl = True } )
                , ( "Meta", { noMods | meta = True } )
                , ( "Alt", { noMods | alt = True } )
                ]
                ++ List.map
                    (\( modName, mods ) ->
                        test ("stays a new line: " ++ modName) <|
                            \_ ->
                                boxWith ""
                                    |> Query.find [ id "report-text" ]
                                    |> Event.simulate (keydownWith "Enter" mods)
                                    |> Event.toResult
                                    |> Result.toMaybe
                                    |> Expect.equal Nothing
                    )
                    [ ( "Shift", { noMods | shift = True } )
                    , ( "Ctrl+Shift", { noMods | shift = True, ctrl = True } )
                    ]
            )
        , test "another key in the text area produces nothing" <|
            \_ ->
                boxWith ""
                    |> Query.find [ id "report-text" ]
                    |> Event.simulate (keydown "a" False)
                    |> Event.toResult
                    |> Result.toMaybe
                    |> Expect.equal Nothing
        , test "the file input is a multiple file input" <|
            \_ ->
                boxWith ""
                    |> Query.find [ id "report-files" ]
                    |> Query.has
                        [ tag "input"
                        , dataPart "files"
                        , attribute (Html.Attributes.type_ "file")
                        , attribute (Html.Attributes.multiple True)
                        ]
        , test "the chosen file names are listed" <|
            \_ ->
                Reporter.reportBox
                    { text = ""
                    , files = [ "shot.png", "log.txt" ]
                    , unsent = Html.text ""
                    , onType = TypedMsg
                    , onFiles = FilesMsg
                    , onDragOver = DraggedOverMsg
                    , onSubmit = SentMsg
                    , onCancel = CancelledMsg
                    , shift = Nothing
                    }
                    |> Query.fromHtml
                    |> Expect.all
                        [ Query.has [ text "shot.png" ]
                        , Query.has [ text "log.txt" ]
                        ]
        , test "dragover on the dropzone is prevented and produces onDragOver" <|
            \_ ->
                boxWith ""
                    |> Query.find [ dataPart "dropzone" ]
                    |> Expect.all
                        [ Event.simulate (Event.custom "dragover" (Encode.object [])) >> Event.expect DraggedOverMsg
                        , Event.simulate (Event.custom "dragover" (Encode.object [])) >> Event.expectPreventDefault
                        ]
        , test "drop on the dropzone is prevented and produces onFiles" <|
            \_ ->
                let
                    drop : ( String, Encode.Value )
                    drop =
                        Event.custom "drop"
                            (Encode.object [ ( "dataTransfer", Encode.object [ ( "files", Encode.list identity [] ) ] ) ])
                in
                boxWith ""
                    |> Query.find [ dataPart "dropzone" ]
                    |> Expect.all
                        [ Event.simulate drop >> Event.expect (FilesMsg [])
                        , Event.simulate drop >> Event.expectPreventDefault
                        ]
        , test "a dropped file is handed on with its name and the browser's object" <|
            \_ ->
                let
                    file : Encode.Value
                    file =
                        Encode.object [ ( "name", Encode.string "shot.png" ) ]

                    drop : ( String, Encode.Value )
                    drop =
                        Event.custom "drop"
                            (Encode.object [ ( "dataTransfer", Encode.object [ ( "files", Encode.list identity [ file ] ) ] ) ])
                in
                boxWith ""
                    |> Query.find [ dataPart "dropzone" ]
                    |> Event.simulate drop
                    |> Event.expect (FilesMsg [ { name = "shot.png", value = file } ])
        , test "the File button reads File and produces onSubmit" <|
            \_ ->
                boxWith ""
                    |> Query.find [ id "report-send" ]
                    |> Expect.all
                        [ Query.has [ tag "button", dataPart "file", exactText "File" ]
                        , Event.simulate Event.click >> Event.expect SentMsg
                        ]
        , test "the Cancel button reads Cancel and produces onCancel" <|
            \_ ->
                boxWith ""
                    |> Query.find [ id "report-cancel" ]
                    |> Expect.all
                        [ Query.has [ tag "button", dataPart "cancel", exactText "Cancel" ]
                        , Event.simulate Event.click >> Event.expect CancelledMsg
                        ]
        , test "what is unsent is drawn directly after Cancel" <|
            \_ ->
                Reporter.reportBox
                    { text = ""
                    , files = []
                    , unsent = Html.div [ Html.Attributes.id "unsent-slot" ] []
                    , onType = TypedMsg
                    , onFiles = FilesMsg
                    , onDragOver = DraggedOverMsg
                    , onSubmit = SentMsg
                    , onCancel = CancelledMsg
                    , shift = Nothing
                    }
                    |> Query.fromHtml
                    |> Query.children []
                    |> Expect.all
                        [ Query.index -2 >> Query.has [ id "report-cancel" ]
                        , Query.index -1 >> Query.has [ id "unsent-slot" ]
                        ]
        , test "with no files the file input's value is empty, so the same file can be chosen again" <|
            \_ ->
                boxWith ""
                    |> Query.find [ id "report-files" ]
                    |> Query.has [ attribute (Html.Attributes.value "") ]
        ]


reportButton : Query.Single Msg
reportButton =
    Reporter.reportButton { onOpen = OpenedMsg }
        |> Query.fromHtml


boxWith : String -> Query.Single Msg
boxWith text_ =
    ViewFixtures.reportBoxWith heard [] text_ Nothing


heard : ViewFixtures.ReportBoxHears Msg
heard =
    { onType = TypedMsg
    , onFiles = FilesMsg
    , onDragOver = DraggedOverMsg
    , onSubmit = SentMsg
    , onCancel = CancelledMsg
    }
