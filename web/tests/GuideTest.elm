module GuideTest exposing (suite)

import Expect
import Fixtures
import Guide
import Html.Attributes
import Test exposing (Test, describe, test)
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, class, containing, exactText, style, tag, text)


suite : Test
suite =
    describe "Guide.view"
        [ test "the samples are drawn in order, each in a figure named for its caption" <|
            \_ ->
                shown
                    |> Query.findAll [ tag "figure" ]
                    |> Expect.all
                        [ Query.count (Expect.atLeast 32)
                        , sample 0 "open"
                        , sample 1 "answered, picked"
                        , sample 2 "answered, typed"
                        , sample 3 "parked"
                        , sample 4 "details closed"
                        , sample 5 "details open"
                        , sample 6 "focused"
                        , sample 7 "typing"
                        , sample 8 "start here"
                        , sample 9 "inactive"
                        , sample 10 "active"
                        , sample 11 "waiting"
                        , sample 12 "waiting, long message"
                        , sample 13 "with answers"
                        , sample 14 "nothing answered"
                        , sample 15 "default"
                        , sample 16 "two projects"
                        , sample 17 "masthead"
                        , sample 18 "bar"
                        , sample 19 "Report button"
                        , sample 20 "keys hint"
                        , sample 21 "empty"
                        , sample 22 "with text"
                        , sample 23 "not filed"
                        , sample 24 "Filed r1"
                        , sample 25 "newer version"
                        , sample 26 "keycap"
                        , sample 27 "key list"
                        , sample 28 "bead shown"
                        , sample 29 "bead error"
                        , sample 30 "bead title"
                        , sample 31 "bead title error"
                        , sample 32 "file shown"
                        , sample 33 "file error"
                        ]
        , test "each figure holds the card piece in the state its caption names" <|
            \_ ->
                figures
                    |> Expect.all
                        [ Query.index 0 >> Query.has [ state "open" ]
                        , Query.index 1 >> Query.has [ state "answered, picked" ]
                        , Query.index 2 >> Query.has [ state "answered, typed" ]
                        , Query.index 3 >> Query.has [ state "parked" ]
                        ]
        , test "the details closed and details open samples are open cards with no place" <|
            \_ ->
                figures
                    |> Expect.all
                        [ Query.index 4
                            >> Expect.all
                                [ Query.has [ state "open", attribute (Html.Attributes.attribute "data-place" "none") ]
                                , Query.find [ tag "details" ] >> Query.hasNot [ openAttribute ]
                                ]
                        , Query.index 5
                            >> Expect.all
                                [ Query.has [ state "open", attribute (Html.Attributes.attribute "data-place" "none") ]
                                , Query.find [ tag "details" ] >> Query.has [ openAttribute ]
                                ]
                        ]
        , test "the focused, typing and start here samples are open cards in their place" <|
            \_ ->
                figures
                    |> Expect.all
                        [ Query.index 6 >> Query.has [ state "open", place "focused" ]
                        , Query.index 7 >> Query.has [ state "open", place "typing" ]
                        , Query.index 8 >> Query.has [ state "open", place "start here" ]
                        ]
        , test "only the typing sample is tagged Typing, and its field holds the typed text" <|
            \_ ->
                figures
                    |> Expect.all
                        [ Query.index 6 >> Query.hasNot [ part "tag" ]
                        , Query.index 7
                            >> Expect.all
                                [ Query.find [ part "tag" ] >> Query.has [ exactText "Typing" ]
                                , Query.find [ tag "textarea" ] >> Query.has [ attribute (Html.Attributes.value "Retry twice, then flag") ]
                                ]
                        ]
        , test "a sample card shows a kind tag" <|
            \_ ->
                shown
                    |> Query.findAll [ piece "card", containing [ class "kind-tag" ] ]
                    |> Query.count (Expect.atLeast 1)
        , test "only the start here sample is tagged Start here" <|
            \_ ->
                figures
                    |> Query.index 8
                    |> Query.find [ part "tag" ]
                    |> Query.has [ exactText "Start here" ]
        , test "the bead shown sample has labels" <|
            \_ ->
                shown
                    |> Query.find [ tag "figure", attribute (Html.Attributes.attribute "data-sample" "bead shown") ]
                    |> Query.findAll [ part "label" ]
                    |> Query.count (Expect.atLeast 1)
        , describe "the style guide shows a started stack with a first prompt"
            (List.map
                (\( caption, folds, openFolds ) ->
                    test caption <|
                        \_ ->
                            shown
                                |> Query.find [ tag "figure", attribute (Html.Attributes.attribute "data-sample" caption) ]
                                |> Query.find [ piece "stack" ]
                                |> Query.find [ part "started" ]
                                |> Expect.all
                                    [ Query.find [ part "started-label" ] >> Query.has [ exactText "started by docket" ]
                                    , Query.find [ part "first-prompt" ]
                                        >> Expect.all
                                            [ Query.findAll [ tag "details" ] >> Query.count (Expect.equal folds)
                                            , Query.findAll [ tag "details", openAttribute ] >> Query.count (Expect.equal openFolds)
                                            ]
                                    ]
                )
                [ ( "started, short prompt", 0, 0 )
                , ( "started, folded prompt", 1, 0 )
                , ( "started, open prompt", 1, 1 )
                ]
            )
        , test "the Rendered text section is a heading of its own" <|
            \_ ->
                shown
                    |> Query.findAll [ tag "h3" ]
                    |> Query.keep (exactText "Rendered text")
                    |> Query.count (Expect.equal 1)
        , describe "the Rendered text section holds a sample of"
            (List.map holds
                [ ( "a heading", [ tag "div", class "md-heading" ] )
                , ( "emphasis", [ tag "em" ] )
                , ( "strong", [ tag "strong" ] )
                , ( "a bulleted list", [ tag "ul", containing [ tag "li" ] ] )
                , ( "a numbered list", [ tag "ol", containing [ tag "li" ] ] )
                , ( "a task list", [ tag "li", containing [ tag "input", attribute (Html.Attributes.type_ "checkbox"), attribute (Html.Attributes.disabled True) ] ] )
                , ( "a table", [ tag "table", containing [ tag "th" ], containing [ tag "td" ] ] )
                , ( "a block quote", [ tag "blockquote" ] )
                , ( "inline code", [ tag "code" ] )
                , ( "a highlighted Go code block", [ tag "pre", containing [ tag "span", class "tok-kd" ] ] )
                , ( "a web link opening in a new tab", [ tag "a", attribute (Html.Attributes.target "_blank"), attribute (Html.Attributes.rel "noopener noreferrer") ] )
                , ( "a path link", [ part "path-link" ] )
                , ( "a bead id link", [ part "bead-link" ] )
                ]
            )
        , test "the Rendered text section holds two code blocks, only one of them highlighted" <|
            \_ ->
                shown
                    |> Query.findAll [ tag "pre" ]
                    |> Expect.all
                        [ Query.count (Expect.equal 2)
                        , Query.keep (containing [ tag "span" ]) >> Query.count (Expect.equal 1)
                        ]
        , test "raw HTML in the sample is shown as its literal text, with no b element" <|
            \_ ->
                shown
                    |> Query.find [ tag "figure", attribute (Html.Attributes.attribute "data-sample" "markdown") ]
                    |> Expect.all
                        [ Query.has [ text "<b>raw html</b> stays as written" ]
                        , Query.hasNot [ tag "b" ]
                        ]
        , test "an image in the sample is shown as its alt text and never as an img" <|
            \_ ->
                shown
                    |> Query.find [ tag "figure", attribute (Html.Attributes.attribute "data-sample" "markdown") ]
                    |> Expect.all
                        [ Query.has [ text "an image shows only its alt text: logo" ]
                        , Query.hasNot [ tag "img" ]
                        ]
        , test "the section headings are Stack, Send, Board and Reporter" <|
            \_ ->
                shown
                    |> Query.findAll [ tag "h3" ]
                    |> Expect.all
                        [ Query.keep (exactText "Stack") >> Query.count (Expect.equal 1)
                        , Query.keep (exactText "Send") >> Query.count (Expect.equal 1)
                        , Query.keep (exactText "Board") >> Query.count (Expect.equal 1)
                        , Query.keep (exactText "Reporter") >> Query.count (Expect.equal 1)
                        ]
        , test "the stack samples are stacks in the state their caption names, one of three answered" <|
            \_ ->
                figures
                    |> Expect.all
                        [ Query.index 9 >> Query.find [ piece "stack" ] >> Query.has [ state "inactive" ]
                        , Query.index 10 >> Query.find [ piece "stack" ] >> Query.has [ state "active" ]
                        , Query.index 9 >> Query.find [ part "count" ] >> Fixtures.countReads "1/3"
                        , Query.index 10 >> Query.find [ part "count" ] >> Fixtures.countReads "1/3"
                        , Query.index 9 >> Query.find [ part "session" ] >> Query.has [ exactText "session-a" ]
                        , Query.index 9 >> Query.find [ part "source" ] >> Query.has [ text "story-1", text "Waiting on the port choice" ]
                        , Query.index 9 >> Query.hasNot [ part "active-label" ]
                        , Query.index 10 >> Query.find [ part "active-label" ] >> Query.has [ exactText "active" ]
                        , Query.index 9 >> Query.find [ piece "send" ] >> Query.find [ tag "button" ] >> Query.has [ exactText "Send 1 answer" ]
                        , Query.index 9 >> Query.findAll [ piece "card" ] >> Query.count (Expect.equal 3)
                        , Query.index 9 >> Query.find [ piece "stack" ] >> cardStates
                        , Query.index 10 >> Query.find [ piece "stack" ] >> cardStates
                        ]
        , test "the waiting sample is a stack flagged as waiting with its message, and the other stack samples are not flagged" <|
            \_ ->
                figures
                    |> Expect.all
                        [ Query.index 11 >> Query.find [ piece "stack" ] >> Query.find [ part "waiting-for" ] >> Query.has [ text "waiting: " ]
                        , Query.index 11 >> Query.find [ piece "stack" ] >> Query.find [ part "waiting" ] >> Query.has [ part "rich-text" ]
                        , Query.index 11 >> Query.find [ part "waiting" ] >> Query.hasNot [ tag "details" ]
                        , Query.index 9 >> Query.hasNot [ part "waiting" ]
                        , Query.index 10 >> Query.hasNot [ part "waiting" ]
                        ]
        , test "the long waiting sample is a flag folded to its first line, the rest behind the fold" <|
            \_ ->
                figures
                    |> Query.index 12
                    |> Query.find [ piece "stack" ]
                    |> Query.find [ part "waiting" ]
                    |> Expect.all
                        [ Query.find [ tag "details" ] >> Query.hasNot [ openAttribute ]
                        , Query.find [ tag "summary" ] >> Query.has [ part "first-line" ]
                        , Query.find [ part "rest" ] >> Query.has [ part "rich-text" ]
                        ]
        , test "the send samples are the send piece with and without answers" <|
            \_ ->
                figures
                    |> Expect.all
                        [ Query.index 13 >> Query.find [ piece "send" ] >> Query.has [ state "with answers" ]
                        , Query.index 13 >> Query.find [ tag "button" ] >> Expect.all [ Query.has [ exactText "Send 1 answer" ], Query.hasNot [ disabledAttribute ] ]
                        , Query.index 14 >> Query.find [ piece "send" ] >> Query.has [ state "nothing answered" ]
                        , Query.index 14 >> Query.find [ tag "button" ] >> Expect.all [ Query.has [ exactText "Send 0 answers" ], Query.has [ disabledAttribute ] ]
                        ]
        , test "the board sample holds one project heading and two stacks, one inactive and one active" <|
            \_ ->
                figures
                    |> Query.index 15
                    |> Expect.all
                        [ Query.find [ piece "board" ] >> Query.has [ state "default" ]
                        , Query.findAll [ part "project" ] >> Query.count (Expect.equal 1)
                        , Query.find [ part "project" ] >> Query.has [ exactText "docket" ]
                        , Query.findAll [ piece "stack" ] >> Query.count (Expect.equal 2)
                        , Query.findAll [ piece "stack" ] >> Query.index 0 >> Query.has [ state "inactive" ]
                        , Query.findAll [ piece "stack" ] >> Query.index 1 >> Query.has [ state "active" ]
                        ]
        , test "the Lanes heading follows the Board heading, Masthead and Bar follow it, and the Lanes sample holds two boards" <|
            \_ ->
                Expect.all
                    [ \_ ->
                        shown
                            |> Query.children [ tag "h3" ]
                            |> Expect.all
                                [ Query.keep (exactText "Lanes") >> Query.count (Expect.equal 1)
                                , Query.index 3 >> Query.has [ exactText "Board" ]
                                , Query.index 4 >> Query.has [ exactText "Lanes" ]
                                , Query.index 5 >> Query.has [ exactText "Masthead" ]
                                , Query.index 6 >> Query.has [ exactText "Bar" ]
                                , Query.index 7 >> Query.has [ exactText "Reporter" ]
                                ]
                    , \_ ->
                        figures
                            |> Query.index 16
                            |> Expect.all
                                [ Query.find [ piece "lanes" ] >> Query.has [ state "default" ]
                                , Query.find [ piece "lanes" ] >> Query.findAll [ piece "board" ] >> Query.count (Expect.equal 2)
                                , Query.findAll [ piece "board" ] >> Query.index 0 >> Query.find [ part "project" ] >> Query.has [ exactText "docket" ]
                                , Query.findAll [ piece "board" ] >> Query.index 1 >> Query.find [ part "project" ] >> Query.has [ exactText "shop" ]
                                , Query.findAll [ piece "board" ] >> Query.index 0 >> Query.find [ piece "stack" ] >> Query.has [ state "active" ]
                                , Query.findAll [ piece "board" ] >> Query.index 1 >> Query.find [ piece "stack" ] >> Query.has [ state "inactive" ]
                                ]
                    ]
                    ()
        , test "the masthead sample is the masthead piece with a summary of sample counts" <|
            \_ ->
                figures
                    |> Query.index 17
                    |> Query.find [ piece "masthead" ]
                    |> Expect.all
                        [ Query.find [ part "summary" ] >> Query.has [ exactText "2 stacks: 2 open, 2 answered, 1 parked" ]
                        , Query.findAll [ tag "h1" ] >> Query.count (Expect.equal 0)
                        ]
        , test "the bar sample is the bar piece holding the heading, the tabs, the keys hint and the Report button" <|
            \_ ->
                figures
                    |> Query.index 18
                    |> Query.find [ piece "bar" ]
                    |> Expect.all
                        [ Query.find [ tag "h1" ] >> Query.has [ exactText "Docket" ]
                        , Query.has [ piece "tabs" ]
                        , Query.has [ part "keys-hint" ]
                        , Query.has [ piece "report-button" ]
                        ]
        , test "the report button sample is the report-button piece in the default state" <|
            \_ ->
                figures
                    |> Query.index 19
                    |> Query.find [ piece "report-button" ]
                    |> Expect.all
                        [ Query.has [ state "default" ]
                        , Query.has [ tag "button" ]
                        , Query.has [ exactText "Report" ]
                        ]
        , test "the report box samples are report boxes in the state their caption names" <|
            \_ ->
                figures
                    |> Expect.all
                        [ Query.index 21 >> Query.find [ piece "report-box" ] >> Query.has [ state "empty" ]
                        , Query.index 22 >> Query.find [ piece "report-box" ] >> Query.has [ state "with text" ]
                        , Query.index 23 >> Query.find [ piece "report-box" ] >> Query.has [ piece "unsent-reports" ]
                        ]
        , test "the empty sample has no text, the with text sample holds the sample text" <|
            \_ ->
                figures
                    |> Expect.all
                        [ Query.index 21 >> Query.find [ part "text" ] >> Query.has [ attribute (Html.Attributes.value "") ]
                        , Query.index 22 >> Query.find [ part "text" ] >> Query.has [ attribute (Html.Attributes.value "The Send button is hidden") ]
                        ]
        , test "only the not filed sample lists unsent reports, one waiting and one refused" <|
            \_ ->
                figures
                    |> Expect.all
                        [ Query.index 21 >> Query.hasNot [ piece "unsent-reports" ]
                        , Query.index 22 >> Query.hasNot [ piece "unsent-reports" ]
                        , Query.index 23 >> Query.findAll [ part "report" ] >> Query.count (Expect.equal 2)
                        , Query.index 23 >> Query.findAll [ part "report" ] >> Query.index 0 >> Query.find [ part "state" ] >> Query.has [ exactText "Waiting for a connection" ]
                        , Query.index 23 >> Query.findAll [ part "report" ] >> Query.index 1 >> Query.find [ part "state" ] >> Query.has [ text "Not filed: " ]
                        , Query.index 23 >> Query.findAll [ part "report" ] >> Query.index 1 >> Query.has [ part "put-back" ]
                        , Query.index 23 >> Query.findAll [ part "report" ] >> Query.index 1 >> Query.has [ part "discard" ]
                        ]
        , test "each report box sample holds the file input, File and Cancel" <|
            \_ ->
                figures
                    |> Expect.all
                        (List.concatMap
                            (\i ->
                                [ Query.index i >> Query.find [ part "files" ] >> Query.has [ tag "input" ]
                                , Query.index i >> Query.find [ part "file" ] >> Query.has [ exactText "File" ]
                                , Query.index i >> Query.find [ part "cancel" ] >> Query.has [ exactText "Cancel" ]
                                ]
                            )
                            [ 21, 22, 23 ]
                        )
        , test "the notice sample is the notice piece holding Filed r1" <|
            \_ ->
                figures
                    |> Query.index 24
                    |> Query.find [ piece "notice" ]
                    |> Expect.all
                        [ Query.has [ state "default" ]
                        , Query.has [ exactText "Filed r1" ]
                        ]
        , test "the newer version sample is the reload piece in the default state" <|
            \_ ->
                figures
                    |> Query.index 25
                    |> Query.find [ piece "reload" ]
                    |> Expect.all
                        [ Query.has [ state "default" ]
                        , Query.has [ exactText "A newer version is ready. " ]
                        , Query.find [ tag "button" ] >> Query.has [ exactText "Reload" ]
                        , Query.has [ exactText " (text you have typed but not sent is lost)" ]
                        ]
        , test "the last section, Connection line, shows the line with its Reload button" <|
            \_ ->
                shown
                    |> Expect.all
                        [ Query.findAll [ tag "h3" ] >> Query.index -1 >> Query.has [ exactText "Connection line" ]
                        , Query.findAll [ tag "figure" ] >> sample -1 "no connection"
                        , Query.findAll [ tag "figure" ]
                            >> Query.index -1
                            >> Query.find [ class "guide-flow" ]
                            >> Query.find [ piece "sync" ]
                            >> Query.children []
                            >> Expect.all
                                [ Query.count (Expect.equal 4)
                                , Query.index 0 >> Query.has [ exactText "No connection since 15:34: the board may be out of date. " ]
                                , Query.index 1 >> Query.has [ tag "br" ]
                                , Query.index 2 >> Query.has [ tag "button", exactText "Reload" ]
                                , Query.index 3 >> Query.has [ exactText " (text you have typed but not sent is lost)" ]
                                ]
                        ]
        , test "the reporter samples are drawn in a guide-flow wrapper" <|
            \_ ->
                figures
                    |> Expect.all
                        (List.map
                            (\( i, name ) -> Query.index i >> Query.find [ class "guide-flow" ] >> Query.has [ piece name ])
                            [ ( 19, "report-button" ), ( 21, "report-box" ), ( 22, "report-box" ), ( 23, "report-box" ), ( 24, "notice" ), ( 25, "reload" ) ]
                        )
        , test "the keycap sample is the keycap piece holding a" <|
            \_ ->
                figures
                    |> Query.index 26
                    |> Query.find [ piece "keycap" ]
                    |> Expect.all
                        [ Query.has [ state "default", exactText "a" ]
                        , Query.has [ class "k" ]
                        ]
        , test "the bead panel samples are bead-panel pieces in the shown and error states" <|
            \_ ->
                figures
                    |> Expect.all
                        [ Query.index 28 >> Query.find [ piece "bead-panel" ] >> Query.has [ state "shown" ]
                        , Query.index 29 >> Query.find [ piece "bead-panel" ] >> Query.has [ state "error" ]
                        ]
        , test "the shown bead sample holds a title, a status and a description" <|
            \_ ->
                figures
                    |> Query.index 28
                    |> Expect.all
                        [ Query.has [ part "id" ]
                        , Query.has [ part "title" ]
                        , Query.has [ part "status" ]
                        , Query.has [ part "description" ]
                        , Query.has [ part "close" ]
                        ]
        , test "the error bead sample holds the sample error and no bead fields" <|
            \_ ->
                figures
                    |> Query.index 29
                    |> Expect.all
                        [ Query.find [ part "error" ] >> Query.has [ exactText "sh-99 was not found in /work/shop" ]
                        , Query.hasNot [ part "title" ]
                        , Query.has [ part "close" ]
                        ]
        , test "the bead title samples are bead-title pieces in the title and error states, holding only the text" <|
            \_ ->
                figures
                    |> Expect.all
                        [ Query.index 30 >> Query.find [ piece "bead-title" ] >> Query.has [ state "title", exactText "Ship the cart" ]
                        , Query.index 31 >> Query.find [ piece "bead-title" ] >> Query.has [ state "error", exactText "sh-99 was not found in /work/shop" ]
                        ]
        , test "the bead title samples are drawn in the page's flow, not placed at an anchor" <|
            \_ ->
                figures
                    |> Expect.all
                        [ Query.index 30 >> Query.hasNot [ class "bead-title-place" ]
                        , Query.index 31 >> Query.hasNot [ class "bead-title-place" ]
                        ]
        , test "the file panel samples are file-panel pieces, one shown as text and one as an error" <|
            \_ ->
                shown
                    |> Expect.all
                        [ Query.find [ sampleNamed "file shown" ] >> Query.find [ piece "file-panel" ] >> Query.has [ state "shown" ]
                        , Query.find [ sampleNamed "file error" ] >> Query.find [ piece "file-panel" ] >> Query.has [ state "error" ]
                        ]
        , test "the shown file sample holds a path, its text and a close button" <|
            \_ ->
                shown
                    |> Query.find [ sampleNamed "file shown" ]
                    |> Expect.all
                        [ Query.has [ part "path" ]
                        , Query.find [ part "text" ] >> Query.has [ attribute (Html.Attributes.style "white-space" "pre-wrap") ]
                        , Query.has [ part "close" ]
                        ]
        , test "the shown file sample marks one line, the third, and shows its text" <|
            \_ ->
                shown
                    |> Query.find [ sampleNamed "file shown" ]
                    |> Query.findAll [ attribute (Html.Attributes.attribute "data-marked" "true") ]
                    |> Expect.all
                        [ Query.count (Expect.equal 1)
                        , Query.index 0 >> Query.has [ attribute (Html.Attributes.attribute "data-line" "3"), exactText "// Carts are kept a day.\n" ]
                        ]
        , test "the shown file sample is a plain file's, named notes.txt" <|
            \_ ->
                shown
                    |> Query.find [ sampleNamed "file shown" ]
                    |> Expect.all
                        [ Query.find [ part "path" ] >> Query.has [ text "notes.txt" ]
                        , Query.find [ part "text" ] >> Query.hasNot [ class "file-text-coloured" ]
                        ]
        , test "the coloured file sample is a shown file-panel piece, coloured, with one line marked" <|
            \_ ->
                shown
                    |> Query.find [ sampleNamed "file coloured" ]
                    |> Expect.all
                        [ Query.find [ piece "file-panel" ] >> Query.has [ state "shown" ]
                        , Query.find [ part "text" ] >> Query.has [ class "file-text-coloured" ]
                        , Query.findAll [ attribute (Html.Attributes.attribute "data-marked" "true") ] >> Query.count (Expect.equal 1)
                        ]
        , test "the image file sample is a shown file-panel piece holding an image" <|
            \_ ->
                shown
                    |> Query.find [ sampleNamed "file image" ]
                    |> Expect.all
                        [ Query.find [ piece "file-panel" ] >> Query.has [ state "shown" ]
                        , Query.find [ part "image" ] >> Query.has [ tag "img" ]
                        , Query.has [ part "path" ]
                        , Query.hasNot [ part "text" ]
                        , Query.has [ part "close" ]
                        ]
        , test "the error file sample holds an error text and no file text" <|
            \_ ->
                shown
                    |> Query.find [ sampleNamed "file error" ]
                    |> Expect.all
                        [ Query.has [ part "path" ]
                        , Query.has [ part "error" ]
                        , Query.hasNot [ part "text" ]
                        , Query.has [ part "close" ]
                        ]
        , test "the Key list heading follows the Keycap heading, the Bead panel and Started stack headings follow it, then Work and Rendered text come before Colours" <|
            \_ ->
                shown
                    |> Query.findAll [ tag "h3" ]
                    |> Expect.all
                        [ Query.keep (exactText "Bead panel") >> Query.count (Expect.equal 1)
                        , Query.index -14 >> Query.has [ exactText "Reporter" ]
                        , Query.index -13 >> Query.has [ exactText "Keycap" ]
                        , Query.index -12 >> Query.has [ exactText "Key list" ]
                        , Query.index -11 >> Query.has [ exactText "On the page" ]
                        , Query.index -10 >> Query.has [ exactText "On a thread" ]
                        , Query.index -9 >> Query.has [ exactText "Bead panel" ]
                        , Query.index -8 >> Query.has [ exactText "Started stack" ]
                        , Query.index -4 >> Query.has [ exactText "Work" ]
                        , Query.index -3 >> Query.has [ exactText "Rendered text" ]
                        , Query.index -2 >> Query.has [ exactText "Colours" ]
                        ]
        , test "the keys hint sample is the keys hint piece, drawn in a guide-flow wrapper" <|
            \_ ->
                figures
                    |> Query.index 20
                    |> Query.find [ class "guide-flow" ]
                    |> Query.has [ part "keys-hint" ]
        , test "the key list sample is the key-list piece, drawn in a guide-flow wrapper" <|
            \_ ->
                figures
                    |> Query.index 27
                    |> Query.find [ class "guide-flow" ]
                    |> Query.has [ piece "key-list" ]
        , describe "the scheduler samples are scheduler pieces, off and on"
            (List.map
                (\( name, says, press ) ->
                    test name <|
                        \_ ->
                            shown
                                |> Query.find [ sampleNamed name ]
                                |> Query.find [ piece "scheduler" ]
                                |> Expect.all
                                    [ Query.find [ part "state" ] >> Query.has [ exactText says ]
                                    , Query.find [ tag "button" ] >> Query.has [ exactText press ]
                                    ]
                )
                [ ( "scheduler off", "Scheduler off", "Start the scheduler" )
                , ( "scheduler on", "Scheduler on", "Stop the scheduler" )
                ]
            )
        , test "the Work section shows a project holding a session holding unit lines" <|
            \_ ->
                shown
                    |> Expect.all
                        [ Query.findAll [ piece "work-project" ] >> Query.count (Expect.atLeast 1)
                        , Query.findAll [ piece "work-session" ] >> Query.count (Expect.atLeast 1)
                        , Query.findAll [ piece "unit" ] >> Query.count (Expect.atLeast 8)
                        ]
        , test "the Work section shows a unit with progress" <|
            \_ ->
                shown
                    |> Query.findAll [ piece "unit", containing [ part "progress" ] ]
                    |> Query.count (Expect.atLeast 1)
        , test "the Work section shows the Message button and an open message box" <|
            \_ ->
                shown
                    |> Expect.all
                        [ Query.findAll [ part "message-button" ] >> Query.count (Expect.atLeast 1)
                        , Query.findAll [ part "message-box" ] >> Query.count (Expect.atLeast 1)
                        ]
        , test "the guide shows the Rename button, an open rename box and a refused rename" <|
            \_ ->
                shown
                    |> Expect.all
                        [ Query.findAll [ part "rename-button" ] >> Query.count (Expect.atLeast 1)
                        , Query.findAll [ part "rename-box" ] >> Query.count (Expect.atLeast 1)
                        , Query.findAll [ part "rename-refused" ] >> Query.count (Expect.atLeast 1)
                        ]
        , describe "the Work section shows a message in each state"
            (List.map
                (\( name, kind, words ) ->
                    test name <|
                        \_ ->
                            shown
                                |> Query.findAll [ part "message", containing [ part kind, containing [ text words ] ] ]
                                |> Query.count (Expect.atLeast 1)
                )
                [ ( "not picked up yet", "message-state", "not picked up yet" )
                , ( "the session has ended", "message-state", "not picked up, the session has ended" )
                , ( "the session was replaced", "message-state", "not picked up, the session was replaced" )
                , ( "not sent yet", "unsent", "Not sent yet" )
                , ( "refused", "refused", "Not sent: " )
                ]
            )
        , test "the Work section has a unit line for each standing in the icon table" <|
            \_ ->
                shown
                    |> Expect.all
                        (List.map
                            (\name -> Query.findAll [ piece "unit", state name ] >> Query.count (Expect.atLeast 1))
                            [ "working", "blocked", "blocked on you", "blocked until", "stopped", "ready to land", "landed", "other" ]
                        )
        , test "the Work section's icons are the icon table's glyphs, each named by its standing label" <|
            \_ ->
                shown
                    |> Expect.all
                        (List.map
                            (\( icon, label ) ->
                                Query.findAll [ part "icon", attribute (Html.Attributes.attribute "aria-label" label) ]
                                    >> Query.keep (exactText icon)
                                    >> Query.count (Expect.atLeast 1)
                            )
                            [ ( "▶", "working" ), ( "‖", "blocked" ), ( "!", "blocked on you" ), ( "◷", "blocked until 14:30" ), ( "■", "stopped" ), ( "✓", "ready to land" ), ( "○", "landed" ), ( "?", "paused" ) ]
                        )
        , test "exactly one Work unit line is opened, showing its details" <|
            \_ ->
                shown
                    |> Expect.all
                        [ Query.findAll [ piece "unit", containing [ attribute (Html.Attributes.attribute "aria-expanded" "true") ] ] >> Query.count (Expect.equal 1)
                        , Query.findAll [ part "details" ] >> Query.count (Expect.equal 1)
                        ]
        , test "the Work section shows an unfolded, a folded and a marked project" <|
            \_ ->
                shown
                    |> Expect.all
                        [ Query.findAll [ piece "work-project", state "unfolded" ] >> Query.count (Expect.atLeast 1)
                        , Query.findAll [ piece "work-project", state "folded" ] >> Query.count (Expect.atLeast 1)
                        , Query.findAll [ piece "work-project", containing [ part "header", attribute (Html.Attributes.attribute "data-blocked" "true") ] ] >> Query.count (Expect.atLeast 1)
                        , Query.findAll [ piece "work-project", state "folded" ] >> Query.index 0 >> Query.findAll [ piece "work-session" ] >> Query.count (Expect.equal 0)
                        ]
        , test "the Work sample lists no session last in its project, as the page does" <|
            \_ ->
                shown
                    |> Query.find [ piece "work-project", containing [ part "label", exactText "no session" ] ]
                    |> Query.findAll [ piece "work-session" ]
                    |> Query.index -1
                    |> Query.find [ part "label" ]
                    |> Query.has [ exactText "no session" ]
        , test "the Work heading is an h3 before Colours" <|
            \_ ->
                shown
                    |> Query.findAll [ tag "h3" ]
                    |> Query.keep (exactText "Work")
                    |> Query.count (Expect.equal 1)
        , test "the Keycap heading follows the Reporter heading" <|
            \_ ->
                shown
                    |> Query.findAll [ tag "h3" ]
                    |> Expect.all
                        [ Query.keep (exactText "Keycap") >> Query.count (Expect.equal 1)
                        , Query.index -14 >> Query.has [ exactText "Reporter" ]
                        , Query.index -13 >> Query.has [ exactText "Keycap" ]
                        ]
        , test "the focused sample shows keycaps and the other card samples show none" <|
            \_ ->
                figures
                    |> Expect.all
                        [ Query.index 6 >> Query.findAll [ piece "keycap" ] >> Query.count (Expect.equal 4)
                        , Query.index 6 >> Query.findAll [ piece "keycap" ] >> Expect.all [ Query.index 0 >> Query.has [ exactText "a" ], Query.index 1 >> Query.has [ exactText "b" ], Query.index 2 >> Query.has [ exactText "p" ], Query.index 3 >> Query.has [ exactText "S-d" ] ]
                        , Query.index 6 >> Query.hasNot [ part "move-keys" ]
                        , Query.index 6 >> Query.find [ tag "textarea" ] >> Query.has [ attribute (Html.Attributes.placeholder "Or type an answer (t)") ]
                        , Query.index 0 >> Query.findAll [ piece "keycap" ] >> Query.count (Expect.equal 0)
                        , Query.index 7 >> Query.findAll [ piece "keycap" ] >> Query.count (Expect.equal 2)
                        , Query.index 8 >> Query.findAll [ piece "keycap" ] >> Query.count (Expect.equal 0)
                        ]
        , test "the colour list names exactly the epic's 34 variables in order" <|
            \_ ->
                shown
                    |> Query.findAll [ part "palette-name" ]
                    |> Expect.all
                        (Query.count (Expect.equal 34)
                            :: List.indexedMap (\i name -> Query.index i >> Query.has [ exactText name ]) paletteNames
                        )
        , test "each swatch is painted with the variable at its position in the list" <|
            \_ ->
                shown
                    |> Query.findAll [ class "swatch" ]
                    |> Expect.all
                        (Query.count (Expect.equal 34)
                            :: List.indexedMap
                                (\i name ->
                                    Query.index i
                                        >> Query.has
                                            [ attribute (Html.Attributes.attribute "data-swatch" name)
                                            , style "background-color" ("var(" ++ name ++ ")")
                                            ]
                                )
                                paletteNames
                        )
        ]


holds : ( String, List Test.Html.Selector.Selector ) -> Test
holds ( name, selectors ) =
    test name <|
        \_ ->
            shown
                |> Query.findAll selectors
                |> Query.count (Expect.atLeast 1)


shown : Query.Single ()
shown =
    Guide.view () |> Query.fromHtml


figures : Query.Multiple ()
figures =
    shown |> Query.findAll [ tag "figure" ]


piece : String -> Test.Html.Selector.Selector
piece name =
    attribute (Html.Attributes.attribute "data-piece" name)


disabledAttribute : Test.Html.Selector.Selector
disabledAttribute =
    attribute (Html.Attributes.disabled True)


sample : Int -> String -> Query.Multiple () -> Expect.Expectation
sample index name =
    Query.index index
        >> Expect.all
            [ Query.has [ attribute (Html.Attributes.attribute "data-sample" name) ]
            , Query.find [ tag "figcaption" ] >> Query.has [ exactText name ]
            ]


state : String -> Test.Html.Selector.Selector
state name =
    attribute (Html.Attributes.attribute "data-state" name)


openAttribute : Test.Html.Selector.Selector
openAttribute =
    attribute (Html.Attributes.attribute "open" "")


place : String -> Test.Html.Selector.Selector
place name =
    attribute (Html.Attributes.attribute "data-place" name)


part : String -> Test.Html.Selector.Selector
part name =
    attribute (Html.Attributes.attribute "data-part" name)


paletteNames : List String
paletteNames =
    [ "--board-ground"
    , "--card-ground"
    , "--ink"
    , "--ink-muted"
    , "--rule"
    , "--focused-ground"
    , "--focused-ink"
    , "--focused-muted"
    , "--focused-line"
    , "--typing-card-line"
    , "--typing-field-line"
    , "--field-ground"
    , "--picked-ground"
    , "--picked-ink"
    , "--answered-label"
    , "--parked-ink"
    , "--active-bar"
    , "--inactive-bar"
    , "--send-ground"
    , "--send-ink"
    , "--disabled-ink"
    , "--error-ink"
    , "--code-ground"
    , "--code-marked"
    , "--code-ink"
    , "--code-keyword"
    , "--code-string"
    , "--code-comment"
    , "--code-number"
    , "--code-function"
    , "--code-type"
    , "--code-builtin"
    , "--code-constant"
    , "--code-operator"
    ]


cardStates : Query.Single msg -> Expect.Expectation
cardStates =
    Query.findAll [ piece "card" ]
        >> Expect.all
            [ Query.index 0 >> Query.has [ state "answered, picked" ]
            , Query.index 1 >> Query.has [ state "open" ]
            , Query.index 2 >> Query.has [ state "open" ]
            ]


sampleNamed : String -> Test.Html.Selector.Selector
sampleNamed name =
    attribute (Html.Attributes.attribute "data-sample" name)
