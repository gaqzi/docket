module Page.GuideTest exposing (suite)

import Expect
import Html.Attributes
import Json.Encode as Encode
import Page.Guide as Guide
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, class, containing, exactText, style, tag, text)
import TestQuery exposing (dataPart, dataPiece, dataPlace, dataState, openAttribute)


suite : Test
suite =
    describe "Guide.view"
        [ test "the samples are drawn in order, each in a figure named for its caption" <|
            \_ ->
                shown
                    |> Query.findAll [ tag "figure" ]
                    |> Expect.all
                        (Query.count (Expect.atLeast 32)
                            :: List.indexedMap sample
                                [ "open"
                                , "answered, picked"
                                , "answered, typed"
                                , "parked"
                                , "details closed"
                                , "details open"
                                , "focused"
                                , "typing"
                                , "start here"
                                , "not sent yet"
                                , "sending"
                                , "change refused"
                                , "quote"
                                , "quote, folded"
                                , "quote, loading"
                                , "quote, refused"
                                , "quote, open"
                                , "option details"
                                , "parked, focused"
                                , "answered, focused"
                                , "inactive"
                                , "active"
                                , "waiting"
                                , "waiting, long message"
                                , "briefing folded"
                                , "briefing open"
                                , "waiting, open"
                                , "with answers"
                                , "nothing answered"
                                , "sending answers"
                                , "send refused"
                                , "default"
                                , "removed"
                                , "removed, not sent yet"
                                , "remove refused"
                                , "two projects"
                                , "masthead"
                                , "notifications off"
                                , "notifications on"
                                , "notifications refused"
                                , "notifications blocked"
                                , "bar"
                                , "bar, no counts"
                                , "Report button"
                                , "keys hint"
                                , "empty"
                                , "with text"
                                , "not filed"
                                , "Filed r1"
                                , "newer version"
                                , "with files"
                                , "not filed, box with text"
                                , "reports list"
                                , "reports list, empty"
                                , "start button, not sent yet"
                                , "start form"
                                , "start form, not sent yet"
                                , "start form, refused"
                                , "start form, no projects"
                                , "start form, on beads"
                                , "start form, no bead left"
                                , "start form, earlier start refused"
                                , "keycap"
                                , "key list"
                                , "key list, no threads"
                                , "key list, beads"
                                , "bead shown"
                                , "bead error"
                                , "bead title"
                                , "bead title error"
                                , "file shown"
                                , "file error"
                                , "scheduler off"
                                , "scheduler on"
                                , "file image"
                                , "file coloured"
                                , "withdrawn while typing"
                                , "sent while typing"
                                , "bead loading"
                                , "file loading"
                                , "bead, every text"
                                , "started, short prompt"
                                , "started, folded prompt"
                                , "started, open prompt"
                                , "started by the scheduler"
                                , "started, landing"
                                , "ended"
                                , "replaced"
                                , "replaced, nowhere to go"
                                , "remove asked"
                                ]
                        )
        , test "each figure holds the card piece in the state its caption names" <|
            \_ ->
                shown
                    |> Expect.all
                        [ byCaption "open" >> Query.has [ dataState "open" ]
                        , byCaption "answered, picked" >> Query.has [ dataState "answered, picked" ]
                        , byCaption "answered, typed" >> Query.has [ dataState "answered, typed" ]
                        , byCaption "parked" >> Query.has [ dataState "parked" ]
                        ]
        , test "the details closed and details open samples are open cards with no place" <|
            \_ ->
                shown
                    |> Expect.all
                        [ byCaption "details closed"
                            >> Expect.all
                                [ Query.has [ dataState "open", attribute (Html.Attributes.attribute "data-place" "none") ]
                                , Query.find [ tag "details" ] >> Query.hasNot [ openAttribute ]
                                ]
                        , byCaption "details open"
                            >> Expect.all
                                [ Query.has [ dataState "open", attribute (Html.Attributes.attribute "data-place" "none") ]
                                , Query.find [ tag "details" ] >> Query.has [ openAttribute ]
                                ]
                        ]
        , test "the focused, typing and start here samples are open cards in their place" <|
            \_ ->
                shown
                    |> Expect.all
                        [ byCaption "focused" >> Query.has [ dataState "open", dataPlace "focused" ]
                        , byCaption "typing" >> Query.has [ dataState "open", dataPlace "typing" ]
                        , byCaption "start here" >> Query.has [ dataState "open", dataPlace "start here" ]
                        ]
        , test "only the typing sample is tagged Typing, and its field holds the typed text" <|
            \_ ->
                shown
                    |> Expect.all
                        [ byCaption "focused" >> Query.hasNot [ dataPart "tag" ]
                        , byCaption "typing"
                            >> Expect.all
                                [ Query.find [ dataPart "tag" ] >> Query.has [ exactText "Typing" ]
                                , Query.find [ tag "textarea" ] >> Query.has [ attribute (Html.Attributes.value "Retry twice, then flag") ]
                                ]
                        ]
        , test "a sample card shows a kind tag" <|
            \_ ->
                shown
                    |> Query.findAll [ dataPiece "card", containing [ class "kind-tag" ] ]
                    |> Query.count (Expect.atLeast 1)
        , test "only the start here sample is tagged Start here" <|
            \_ ->
                shown
                    |> byCaption "start here"
                    |> Query.find [ dataPart "tag" ]
                    |> Query.has [ exactText "Start here" ]
        , test "the bead shown sample has labels" <|
            \_ ->
                shown
                    |> Query.find [ tag "figure", attribute (Html.Attributes.attribute "data-sample" "bead shown") ]
                    |> Query.findAll [ dataPart "label" ]
                    |> Query.count (Expect.atLeast 1)
        , describe "the style guide shows a started stack with a first prompt"
            (List.map
                (\( caption, folds, openFolds ) ->
                    test caption <|
                        \_ ->
                            shown
                                |> Query.find [ tag "figure", attribute (Html.Attributes.attribute "data-sample" caption) ]
                                |> Query.find [ dataPiece "stack" ]
                                |> Query.find [ dataPart "started" ]
                                |> Expect.all
                                    [ Query.find [ dataPart "started-label" ] >> Query.has [ exactText "started by docket" ]
                                    , Query.find [ dataPart "first-prompt" ]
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
                , ( "a path link", [ dataPart "path-link" ] )
                , ( "a bead id link", [ dataPart "bead-link" ] )
                ]
            )
        , test "the Rendered text section holds two code blocks, only one of them highlighted" <|
            \_ ->
                shown
                    |> byCaption "markdown"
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
                shown
                    |> Expect.all
                        [ byCaption "inactive" >> Query.find [ dataPiece "stack" ] >> Query.has [ dataState "inactive" ]
                        , byCaption "active" >> Query.find [ dataPiece "stack" ] >> Query.has [ dataState "active" ]
                        , byCaption "inactive" >> Query.find [ dataPart "count" ] >> TestQuery.countReads "1/3"
                        , byCaption "active" >> Query.find [ dataPart "count" ] >> TestQuery.countReads "1/3"
                        , byCaption "inactive" >> Query.find [ dataPart "session" ] >> Query.has [ exactText "session-a" ]
                        , byCaption "inactive" >> Query.find [ dataPart "source" ] >> Query.has [ text "story-1", text "Waiting on the port choice" ]
                        , byCaption "inactive" >> Query.hasNot [ dataPart "active-label" ]
                        , byCaption "active" >> Query.find [ dataPart "active-label" ] >> Query.has [ exactText "active" ]
                        , byCaption "inactive" >> Query.find [ dataPiece "send" ] >> Query.find [ tag "button" ] >> Query.has [ exactText "Send 1 answer" ]
                        , byCaption "inactive" >> Query.findAll [ dataPiece "card" ] >> Query.count (Expect.equal 3)
                        , byCaption "inactive" >> Query.find [ dataPiece "stack" ] >> cardStates
                        , byCaption "active" >> Query.find [ dataPiece "stack" ] >> cardStates
                        ]
        , test "the waiting sample is a stack flagged as waiting with its message, and the other stack samples are not flagged" <|
            \_ ->
                shown
                    |> Expect.all
                        [ byCaption "waiting" >> Query.find [ dataPiece "stack" ] >> Query.find [ dataPart "waiting-for" ] >> Query.has [ text "waiting: " ]
                        , byCaption "waiting" >> Query.find [ dataPiece "stack" ] >> Query.find [ dataPart "waiting" ] >> Query.has [ dataPart "rich-text" ]
                        , byCaption "waiting" >> Query.find [ dataPart "waiting" ] >> Query.hasNot [ tag "details" ]
                        , byCaption "inactive" >> Query.hasNot [ dataPart "waiting" ]
                        , byCaption "active" >> Query.hasNot [ dataPart "waiting" ]
                        ]
        , test "the long waiting sample is a flag folded to its first line, the rest behind the fold" <|
            \_ ->
                shown
                    |> byCaption "waiting, long message"
                    |> Query.find [ dataPiece "stack" ]
                    |> Query.find [ dataPart "waiting" ]
                    |> Expect.all
                        [ Query.find [ tag "details" ] >> Query.hasNot [ openAttribute ]
                        , Query.find [ tag "summary" ] >> Query.has [ dataPart "first-line" ]
                        , Query.find [ dataPart "rest" ] >> Query.has [ dataPart "rich-text" ]
                        ]
        , test "the send samples are the send piece with and without answers" <|
            \_ ->
                shown
                    |> Expect.all
                        [ byCaption "with answers" >> Query.find [ dataPiece "send" ] >> Query.has [ dataState "with answers" ]
                        , byCaption "with answers" >> Query.find [ tag "button" ] >> Expect.all [ Query.has [ exactText "Send 1 answer" ], Query.hasNot [ disabledAttribute ] ]
                        , byCaption "nothing answered" >> Query.find [ dataPiece "send" ] >> Query.has [ dataState "nothing answered" ]
                        , byCaption "nothing answered" >> Query.find [ tag "button" ] >> Expect.all [ Query.has [ exactText "Send 0 answers" ], Query.has [ disabledAttribute ] ]
                        ]
        , test "the board sample holds one project heading and two stacks, one inactive and one active" <|
            \_ ->
                shown
                    |> byCaption "default"
                    |> Expect.all
                        [ Query.find [ dataPiece "board" ] >> Query.has [ dataState "default" ]
                        , Query.findAll [ dataPart "project" ] >> Query.count (Expect.equal 1)
                        , Query.find [ dataPart "project" ] >> Query.has [ exactText "docket" ]
                        , Query.findAll [ dataPiece "stack" ] >> Query.count (Expect.equal 2)
                        , Query.findAll [ dataPiece "stack" ] >> Query.index 0 >> Query.has [ dataState "inactive" ]
                        , Query.findAll [ dataPiece "stack" ] >> Query.index 1 >> Query.has [ dataState "active" ]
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
                        shown
                            |> byCaption "two projects"
                            |> Expect.all
                                [ Query.find [ dataPiece "lanes" ] >> Query.has [ dataState "default" ]
                                , Query.find [ dataPiece "lanes" ] >> Query.findAll [ dataPiece "board" ] >> Query.count (Expect.equal 2)
                                , Query.findAll [ dataPiece "board" ] >> Query.index 0 >> Query.find [ dataPart "project" ] >> Query.has [ exactText "docket" ]
                                , Query.findAll [ dataPiece "board" ] >> Query.index 1 >> Query.find [ dataPart "project" ] >> Query.has [ exactText "shop" ]
                                , Query.findAll [ dataPiece "board" ] >> Query.index 0 >> Query.find [ dataPiece "stack" ] >> Query.has [ dataState "active" ]
                                , Query.findAll [ dataPiece "board" ] >> Query.index 1 >> Query.find [ dataPiece "stack" ] >> Query.has [ dataState "inactive" ]
                                ]
                    ]
                    ()
        , test "the masthead sample is the masthead piece with a summary of sample counts" <|
            \_ ->
                shown
                    |> byCaption "masthead"
                    |> Query.find [ dataPiece "masthead" ]
                    |> Expect.all
                        [ Query.find [ dataPart "summary" ] >> Query.has [ exactText "2 stacks: 2 open, 2 answered, 1 parked" ]
                        , Query.findAll [ tag "h1" ] >> Query.count (Expect.equal 0)
                        ]
        , test "the bar sample is the bar piece holding the heading, the tabs, the keys hint and the Report button" <|
            \_ ->
                shown
                    |> byCaption "bar"
                    |> Query.find [ dataPiece "bar" ]
                    |> Expect.all
                        [ Query.find [ tag "h1" ] >> Query.has [ exactText "Docket" ]
                        , Query.has [ dataPiece "tabs" ]
                        , Query.has [ dataPart "keys-hint" ]
                        , Query.has [ dataPiece "report-button" ]
                        ]
        , test "the report button sample is the report-button piece in the default state" <|
            \_ ->
                shown
                    |> byCaption "Report button"
                    |> Query.find [ dataPiece "report-button" ]
                    |> Expect.all
                        [ Query.has [ dataState "default" ]
                        , Query.has [ tag "button" ]
                        , Query.has [ exactText "Report" ]
                        ]
        , test "the report box samples are report boxes in the state their caption names" <|
            \_ ->
                shown
                    |> Expect.all
                        [ byCaption "empty" >> Query.find [ dataPiece "report-box" ] >> Query.has [ dataState "empty" ]
                        , byCaption "with text" >> Query.find [ dataPiece "report-box" ] >> Query.has [ dataState "with text" ]
                        , byCaption "not filed" >> Query.find [ dataPiece "report-box" ] >> Query.has [ dataPiece "unsent-reports" ]
                        ]
        , test "the empty sample has no text, the with text sample holds the sample text" <|
            \_ ->
                shown
                    |> Expect.all
                        [ byCaption "empty" >> Query.find [ dataPart "text" ] >> Query.has [ attribute (Html.Attributes.value "") ]
                        , byCaption "with text" >> Query.find [ dataPart "text" ] >> Query.has [ attribute (Html.Attributes.value "The Send button is hidden") ]
                        ]
        , test "the not filed sample lists unsent reports, one waiting and one refused, and the empty and with text samples none" <|
            \_ ->
                shown
                    |> Expect.all
                        [ byCaption "empty" >> Query.hasNot [ dataPiece "unsent-reports" ]
                        , byCaption "with text" >> Query.hasNot [ dataPiece "unsent-reports" ]
                        , byCaption "not filed" >> Query.findAll [ dataPart "report" ] >> Query.count (Expect.equal 2)
                        , byCaption "not filed" >> Query.findAll [ dataPart "report" ] >> Query.index 0 >> Query.find [ dataPart "state" ] >> Query.has [ exactText "Waiting for a connection" ]
                        , byCaption "not filed" >> Query.findAll [ dataPart "report" ] >> Query.index 1 >> Query.find [ dataPart "state" ] >> Query.has [ text "Not filed: " ]
                        , byCaption "not filed" >> Query.findAll [ dataPart "report" ] >> Query.index 1 >> Query.has [ dataPart "put-back" ]
                        , byCaption "not filed" >> Query.findAll [ dataPart "report" ] >> Query.index 1 >> Query.has [ dataPart "discard" ]
                        ]
        , test "each report box sample holds the file input, File and Cancel" <|
            \_ ->
                shown
                    |> Expect.all
                        (List.concatMap
                            (\name ->
                                [ byCaption name >> Query.find [ dataPart "files" ] >> Query.has [ tag "input" ]
                                , byCaption name >> Query.find [ dataPart "file" ] >> Query.has [ exactText "File" ]
                                , byCaption name >> Query.find [ dataPart "cancel" ] >> Query.has [ exactText "Cancel" ]
                                ]
                            )
                            [ "empty", "with text", "not filed" ]
                        )
        , test "the notice sample is the notice piece holding Filed r1" <|
            \_ ->
                shown
                    |> byCaption "Filed r1"
                    |> Query.find [ dataPiece "notice" ]
                    |> Expect.all
                        [ Query.has [ dataState "default" ]
                        , Query.has [ exactText "Filed r1" ]
                        ]
        , test "the newer version sample is the reload piece in the default state" <|
            \_ ->
                shown
                    |> byCaption "newer version"
                    |> Query.find [ dataPiece "reload" ]
                    |> Expect.all
                        [ Query.has [ dataState "default" ]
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
                            >> Query.find [ dataPiece "sync" ]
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
                shown
                    |> Expect.all
                        (List.map
                            (\( caption, name ) -> byCaption caption >> Query.find [ class "guide-flow" ] >> Query.has [ dataPiece name ])
                            [ ( "Report button", "report-button" ), ( "empty", "report-box" ), ( "with text", "report-box" ), ( "not filed", "report-box" ), ( "Filed r1", "notice" ), ( "newer version", "reload" ) ]
                        )
        , test "the keycap sample is the keycap piece holding a" <|
            \_ ->
                shown
                    |> byCaption "keycap"
                    |> Query.find [ dataPiece "keycap" ]
                    |> Expect.all
                        [ Query.has [ dataState "default", exactText "a" ]
                        , Query.has [ class "k" ]
                        ]
        , test "the bead panel samples are bead-panel pieces in the shown and error states" <|
            \_ ->
                shown
                    |> Expect.all
                        [ byCaption "bead shown" >> Query.find [ dataPiece "bead-panel" ] >> Query.has [ dataState "shown" ]
                        , byCaption "bead error" >> Query.find [ dataPiece "bead-panel" ] >> Query.has [ dataState "error" ]
                        ]
        , test "the shown bead sample holds a title, a status and a description" <|
            \_ ->
                shown
                    |> byCaption "bead shown"
                    |> Expect.all
                        [ Query.has [ dataPart "id" ]
                        , Query.has [ dataPart "title" ]
                        , Query.has [ dataPart "status" ]
                        , Query.has [ dataPart "description" ]
                        , Query.has [ dataPart "close" ]
                        ]
        , test "the error bead sample holds the sample error and no bead fields" <|
            \_ ->
                shown
                    |> byCaption "bead error"
                    |> Expect.all
                        [ Query.find [ dataPart "error" ] >> Query.has [ exactText "sh-99 was not found in /work/shop" ]
                        , Query.hasNot [ dataPart "title" ]
                        , Query.has [ dataPart "close" ]
                        ]
        , test "the bead title samples are bead-title pieces in the title and error states, holding only the text" <|
            \_ ->
                shown
                    |> Expect.all
                        [ byCaption "bead title" >> Query.find [ dataPiece "bead-title" ] >> Query.has [ dataState "title", exactText "Ship the cart" ]
                        , byCaption "bead title error" >> Query.find [ dataPiece "bead-title" ] >> Query.has [ dataState "error", exactText "sh-99 was not found in /work/shop" ]
                        ]
        , test "the bead title samples are drawn in the page's flow, not placed at an anchor" <|
            \_ ->
                shown
                    |> Expect.all
                        [ byCaption "bead title" >> Query.hasNot [ class "bead-title-place" ]
                        , byCaption "bead title error" >> Query.hasNot [ class "bead-title-place" ]
                        ]
        , test "the file panel samples are file-panel pieces, one shown as text and one as an error" <|
            \_ ->
                shown
                    |> Expect.all
                        [ Query.find [ sampleNamed "file shown" ] >> Query.find [ dataPiece "file-panel" ] >> Query.has [ dataState "shown" ]
                        , Query.find [ sampleNamed "file error" ] >> Query.find [ dataPiece "file-panel" ] >> Query.has [ dataState "error" ]
                        ]
        , test "the shown file sample holds a path, its text and a close button" <|
            \_ ->
                shown
                    |> Query.find [ sampleNamed "file shown" ]
                    |> Expect.all
                        [ Query.has [ dataPart "path" ]
                        , Query.find [ dataPart "text" ] >> Query.has [ attribute (Html.Attributes.style "white-space" "pre-wrap") ]
                        , Query.has [ dataPart "close" ]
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
                        [ Query.find [ dataPart "path" ] >> Query.has [ text "notes.txt" ]
                        , Query.find [ dataPart "text" ] >> Query.hasNot [ class "file-text-coloured" ]
                        ]
        , test "the coloured file sample is a shown file-panel piece, coloured, with one line marked" <|
            \_ ->
                shown
                    |> Query.find [ sampleNamed "file coloured" ]
                    |> Expect.all
                        [ Query.find [ dataPiece "file-panel" ] >> Query.has [ dataState "shown" ]
                        , Query.find [ dataPart "text" ] >> Query.has [ class "file-text-coloured" ]
                        , Query.findAll [ attribute (Html.Attributes.attribute "data-marked" "true") ] >> Query.count (Expect.equal 1)
                        ]
        , test "the image file sample is a shown file-panel piece holding an image" <|
            \_ ->
                shown
                    |> Query.find [ sampleNamed "file image" ]
                    |> Expect.all
                        [ Query.find [ dataPiece "file-panel" ] >> Query.has [ dataState "shown" ]
                        , Query.find [ dataPart "image" ] >> Query.has [ tag "img" ]
                        , Query.has [ dataPart "path" ]
                        , Query.hasNot [ dataPart "text" ]
                        , Query.has [ dataPart "close" ]
                        ]
        , test "the error file sample holds an error text and no file text" <|
            \_ ->
                shown
                    |> Query.find [ sampleNamed "file error" ]
                    |> Expect.all
                        [ Query.has [ dataPart "path" ]
                        , Query.has [ dataPart "error" ]
                        , Query.hasNot [ dataPart "text" ]
                        , Query.has [ dataPart "close" ]
                        ]
        , test "each section is its heading, then the block that holds its samples, in this order" <|
            \_ ->
                shown
                    |> Query.children []
                    |> sectionsAre
                        [ ( "Card", sampleNamed "open" )
                        , ( "Stack", sampleNamed "inactive" )
                        , ( "Send", sampleNamed "with answers" )
                        , ( "Board", sampleNamed "default" )
                        , ( "Lanes", sampleNamed "two projects" )
                        , ( "Masthead", sampleNamed "masthead" )
                        , ( "Bar", sampleNamed "bar" )
                        , ( "Reporter", sampleNamed "Report button" )
                        , ( "Start form", sampleNamed "start button, not sent yet" )
                        , ( "Keycap", sampleNamed "keycap" )
                        , ( "Key list", sampleNamed "key list" )
                        , ( "Bead panel", sampleNamed "bead shown" )
                        , ( "Started stack", sampleNamed "started, short prompt" )
                        , ( "Work", sampleNamed "tree" )
                        , ( "Feed", sampleNamed "feed" )
                        , ( "Rendered text", sampleNamed "markdown" )
                        , ( "Colours", class "swatch-row" )
                        , ( "Connection line", sampleNamed "no connection" )
                        ]
        , test "the key list sample's groups are On the page, then On a thread" <|
            \_ ->
                shown
                    |> byCaption "key list"
                    |> Query.findAll [ tag "h3" ]
                    |> Expect.all
                        [ Query.count (Expect.equal 2)
                        , Query.index 0 >> Query.has [ exactText "On the page" ]
                        , Query.index 1 >> Query.has [ exactText "On a thread" ]
                        ]
        , test "the keys hint sample is the keys hint piece, drawn in a guide-flow wrapper" <|
            \_ ->
                shown
                    |> byCaption "keys hint"
                    |> Query.find [ class "guide-flow" ]
                    |> Query.has [ dataPart "keys-hint" ]
        , test "the key list sample is the key-list piece, drawn in a guide-flow wrapper" <|
            \_ ->
                shown
                    |> byCaption "key list"
                    |> Query.find [ class "guide-flow" ]
                    |> Query.has [ dataPiece "key-list" ]
        , describe "the scheduler samples are scheduler pieces, off and on"
            (List.map
                (\( name, says, press ) ->
                    test name <|
                        \_ ->
                            shown
                                |> Query.find [ sampleNamed name ]
                                |> Query.find [ dataPiece "scheduler" ]
                                |> Expect.all
                                    [ Query.find [ dataPart "state" ] >> Query.has [ exactText says ]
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
                        [ Query.findAll [ dataPiece "work-project" ] >> Query.count (Expect.atLeast 1)
                        , Query.findAll [ dataPiece "work-session" ] >> Query.count (Expect.atLeast 1)
                        , Query.findAll [ dataPiece "unit" ] >> Query.count (Expect.atLeast 8)
                        ]
        , test "the Work section shows a unit with progress" <|
            \_ ->
                shown
                    |> Query.findAll [ dataPiece "unit", containing [ dataPart "progress" ] ]
                    |> Query.count (Expect.atLeast 1)
        , test "the Work section shows the Message button and an open message box" <|
            \_ ->
                shown
                    |> Expect.all
                        [ Query.findAll [ dataPart "message-button" ] >> Query.count (Expect.atLeast 1)
                        , Query.findAll [ dataPart "message-box" ] >> Query.count (Expect.atLeast 1)
                        ]
        , test "the guide shows the Rename button, an open rename box and a refused rename" <|
            \_ ->
                shown
                    |> Expect.all
                        [ Query.findAll [ dataPart "rename-button" ] >> Query.count (Expect.atLeast 1)
                        , Query.findAll [ dataPart "rename-box" ] >> Query.count (Expect.atLeast 1)
                        , Query.findAll [ dataPart "rename-refused" ] >> Query.count (Expect.atLeast 1)
                        ]
        , describe "the Work section shows a message in each state"
            (List.map
                (\( name, kind, words ) ->
                    test name <|
                        \_ ->
                            shown
                                |> Query.findAll [ dataPart "message", containing [ dataPart kind, containing [ text words ] ] ]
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
                            (\name -> Query.findAll [ dataPiece "unit", dataState name ] >> Query.count (Expect.atLeast 1))
                            [ "working", "blocked", "blocked on you", "blocked until", "stopped", "ready to land", "landed", "other" ]
                        )
        , test "the Work section's icons are the icon table's glyphs, each named by its standing label" <|
            \_ ->
                shown
                    |> Expect.all
                        (List.map
                            (\( icon, label ) ->
                                Query.findAll [ dataPart "icon", attribute (Html.Attributes.attribute "aria-label" label) ]
                                    >> Query.keep (exactText icon)
                                    >> Query.count (Expect.atLeast 1)
                            )
                            [ ( "▶", "working" ), ( "‖", "blocked" ), ( "!", "blocked on you" ), ( "◷", "blocked until 14:30" ), ( "■", "stopped" ), ( "✓", "ready to land" ), ( "○", "landed" ), ( "?", "paused" ) ]
                        )
        , test "exactly one Work unit line is opened, showing its details" <|
            \_ ->
                shown
                    |> Expect.all
                        [ Query.findAll [ dataPiece "unit", containing [ attribute (Html.Attributes.attribute "aria-expanded" "true") ] ] >> Query.count (Expect.equal 1)
                        , Query.findAll [ dataPart "details" ] >> Query.count (Expect.equal 1)
                        ]
        , test "the Work section shows an unfolded, a folded and a marked project" <|
            \_ ->
                shown
                    |> Expect.all
                        [ Query.findAll [ dataPiece "work-project", dataState "unfolded" ] >> Query.count (Expect.atLeast 1)
                        , Query.findAll [ dataPiece "work-project", dataState "folded" ] >> Query.count (Expect.atLeast 1)
                        , Query.findAll [ dataPiece "work-project", containing [ dataPart "header", attribute (Html.Attributes.attribute "data-blocked" "true") ] ] >> Query.count (Expect.atLeast 1)
                        , Query.findAll [ dataPiece "work-project", dataState "folded" ] >> Query.index 0 >> Query.findAll [ dataPiece "work-session" ] >> Query.count (Expect.equal 0)
                        ]
        , test "the Work sample lists no session last in its project, as the page does" <|
            \_ ->
                shown
                    |> Query.find [ dataPiece "work-project", containing [ dataPart "label", exactText "no session" ] ]
                    |> Query.findAll [ dataPiece "work-session" ]
                    |> Query.index -1
                    |> Query.find [ dataPart "label" ]
                    |> Query.has [ exactText "no session" ]
        , test "the Work heading is an h3 before Colours" <|
            \_ ->
                shown
                    |> Query.findAll [ tag "h3" ]
                    |> Query.keep (exactText "Work")
                    |> Query.count (Expect.equal 1)
        , test "the focused sample shows keycaps and the other card samples show none" <|
            \_ ->
                shown
                    |> Expect.all
                        [ byCaption "focused" >> Query.findAll [ dataPiece "keycap" ] >> Query.count (Expect.equal 4)
                        , byCaption "focused" >> Query.findAll [ dataPiece "keycap" ] >> Expect.all [ Query.index 0 >> Query.has [ exactText "a" ], Query.index 1 >> Query.has [ exactText "b" ], Query.index 2 >> Query.has [ exactText "p" ], Query.index 3 >> Query.has [ exactText "S-d" ] ]
                        , byCaption "focused" >> Query.hasNot [ dataPart "move-keys" ]
                        , byCaption "focused" >> Query.find [ tag "textarea" ] >> Query.has [ attribute (Html.Attributes.placeholder "Or type an answer (t)") ]
                        , byCaption "open" >> Query.findAll [ dataPiece "keycap" ] >> Query.count (Expect.equal 0)
                        , byCaption "typing" >> Query.findAll [ dataPiece "keycap" ] >> Query.count (Expect.equal 2)
                        , byCaption "start here" >> Query.findAll [ dataPiece "keycap" ] >> Query.count (Expect.equal 0)
                        ]
        , test "the colour list names exactly the epic's 34 variables in order" <|
            \_ ->
                shown
                    |> Query.findAll [ dataPart "palette-name" ]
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
        , test "the Feed section holds its two samples, in a wide block" <|
            \_ ->
                shown
                    |> Query.find [ class "samples-wide", containing [ sampleNamed "feed" ] ]
                    |> Query.findAll [ tag "figure" ]
                    |> Expect.all
                        [ Query.count (Expect.equal 2)
                        , sample 0 "feed"
                        , sample 1 "feed, nothing to read"
                        ]
        , test "the feed sample is the feed with two entries, each with its title, session, project, time, text and Mark read" <|
            \_ ->
                feedSample
                    |> Expect.all
                        [ Query.find [ dataPiece "feed" ] >> Query.has [ dataState "default" ]
                        , Query.findAll [ dataPiece "feed-entry" ]
                            >> Expect.all
                                [ Query.count (Expect.equal 2)
                                , Query.index 0 >> entryReads "The cart is ready" (text "Totals are shown, see ")
                                , Query.index 1 >> entryReads "The fonts are fixed" (exactText "Every heading uses one size.")
                                ]
                        ]
        , test "the first feed entry's text holds a bead link" <|
            \_ ->
                feedSample
                    |> Query.findAll [ dataPiece "feed-entry" ]
                    |> Query.index 0
                    |> Query.findAll [ dataPart "rich-text" ]
                    |> Query.index 1
                    |> Query.has [ dataPart "bead-link" ]
        , test "only the second feed entry reads that it was not sent" <|
            \_ ->
                feedSample
                    |> Query.findAll [ dataPiece "feed-entry" ]
                    |> Expect.all
                        [ Query.index 0 >> Query.hasNot [ dataPart "refused" ]
                        , Query.index 1 >> Query.find [ dataPart "refused" ] >> Query.has [ exactText "Not sent: docket is stopping" ]
                        ]
        , test "the feed, nothing to read sample is the feed with no entry" <|
            \_ ->
                shown
                    |> Query.find [ sampleNamed "feed, nothing to read" ]
                    |> Expect.all
                        [ Query.find [ dataPiece "feed" ] >> Query.has [ dataState "empty" ]
                        , Query.has [ exactText "Nothing to read" ]
                        , Query.findAll [ dataPiece "feed-entry" ] >> Query.count (Expect.equal 0)
                        ]
        , test "pressing Mark read sends the guide's one message, which changes nothing" <|
            \_ ->
                feedSample
                    |> Query.findAll [ dataPart "mark-read" ]
                    |> Query.index 0
                    |> Event.simulate Event.click
                    |> Event.expect ()
        , test "the Card section holds its twenty samples, and the Stack section follows it" <|
            \_ ->
                shown
                    |> Query.children []
                    |> Expect.all
                        [ Query.index 1 >> Query.has [ tag "h3", exactText "Card" ]
                        , Query.index 2 >> Query.findAll [ tag "figure" ] >> Query.count (Expect.equal 20)
                        , Query.index 3 >> Query.has [ tag "h3", exactText "Stack" ]
                        ]
        , test "the not sent yet and sending samples are open cards with their mark, and only the sending one is disabled" <|
            \_ ->
                shown
                    |> Expect.all
                        [ byCaption "not sent yet"
                            >> Expect.all
                                [ Query.has [ dataPiece "card", dataState "open" ]
                                , Query.find [ dataPart "unsent" ] >> Query.has [ exactText "Not sent yet" ]
                                , Query.hasNot [ dataPart "refused" ]
                                , Query.findAll [ disabledAttribute ] >> Query.count (Expect.equal 0)
                                ]
                        , byCaption "sending"
                            >> Expect.all
                                [ Query.has [ dataPiece "card", dataState "open" ]
                                , Query.find [ dataPart "unsent" ] >> Query.has [ exactText "Sending" ]
                                , Query.hasNot [ dataPart "refused" ]
                                , Query.findAll [ class "option" ] >> Query.count (Expect.equal 2)
                                , Query.findAll [ tag "button", class "option", disabledAttribute ] >> Query.count (Expect.equal 2)
                                , Query.find [ class "actions" ]
                                    >> Expect.all
                                        [ Query.findAll [ tag "button" ] >> Query.count (Expect.equal 2)
                                        , Query.findAll [ tag "button", disabledAttribute ] >> Query.count (Expect.equal 2)
                                        , Query.find [ tag "textarea" ] >> Query.has [ disabledAttribute ]
                                        ]
                                ]
                        ]
        , test "the change refused sample is a card that reads why its change was not applied" <|
            \_ ->
                shown
                    |> byCaption "change refused"
                    |> Expect.all
                        [ Query.find [ dataPart "refused" ] >> Query.has [ exactText "Not applied: docket is stopping" ]
                        , Query.hasNot [ dataPart "unsent" ]
                        , Query.findAll [ disabledAttribute ] >> Query.count (Expect.equal 0)
                        ]
        , test "the quote sample quotes an earlier question and answer as no button" <|
            \_ ->
                shown
                    |> byCaption "quote"
                    |> Query.find [ dataPart "follows" ]
                    |> Expect.all
                        [ quoteReads
                        , Query.findAll [ tag "button" ] >> Query.count (Expect.equal 0)
                        , Query.hasNot [ dataPart "follows-status" ]
                        ]
        , test "the quote, folded sample quotes the same as a button that is not open" <|
            \_ ->
                shown
                    |> byCaption "quote, folded"
                    |> Query.find [ dataPart "follows" ]
                    |> Expect.all
                        [ quoteReads
                        , Query.find [ tag "button" ]
                            >> Expect.all
                                [ Query.has [ expanded "false" ]
                                , Query.has [ dataPart "follows-question" ]
                                , Query.has [ dataPart "follows-answer" ]
                                ]
                        , Query.hasNot [ dataPart "follows-status" ]
                        , Query.hasNot [ dataPart "follows-briefing" ]
                        ]
        , describe "an open quote with no earlier card says why last, under the question and answer"
            (List.map
                (\( caption, says ) ->
                    test caption <|
                        \_ ->
                            shown
                                |> byCaption caption
                                |> Query.find [ dataPart "follows" ]
                                |> Expect.all
                                    [ quoteReads
                                    , Query.find [ tag "button" ] >> Query.has [ expanded "true" ]
                                    , Query.children [] >> Query.index -1 >> Query.has [ dataPart "follows-status", exactText says ]
                                    , Query.hasNot [ dataPart "follows-briefing" ]
                                    ]
                )
                [ ( "quote, loading", "Loading" )
                , ( "quote, refused", "docket is stopping" )
                ]
            )
        , test "the quote, open sample shows the whole earlier card, with the option that was its answer marked" <|
            \_ ->
                shown
                    |> byCaption "quote, open"
                    |> Query.find [ dataPart "follows" ]
                    |> Expect.all
                        [ Query.find [ tag "button" ]
                            >> Expect.all
                                [ Query.has [ expanded "true" ]
                                , Query.find [ dataPart "follows-question" ] >> Query.has [ exactText "Which database?" ]
                                ]
                        , Query.find [ dataPart "follows-briefing" ] >> Query.has [ text "The cart has to be kept somewhere." ]
                        , Query.findAll [ dataPart "follows-option" ]
                            >> Expect.all
                                [ Query.count (Expect.equal 2)
                                , Query.index 0 >> Query.has [ dataState "answer", text "SQLite" ]
                                , Query.index 1 >> Query.has [ text "Postgres" ]
                                , Query.index 1 >> Query.hasNot [ dataState "answer" ]
                                ]
                        , Query.find [ dataPart "follows-suggestion" ] >> Query.has [ text "Use SQLite", text "It needs no server." ]
                        , Query.find [ dataPart "follows-detail" ] >> Query.has [ text "Backups", text "The file is copied each night." ]
                        , Query.hasNot [ dataPart "follows-status" ]
                        ]
        , test "the option details sample has the box of one option's details under the options" <|
            \_ ->
                shown
                    |> byCaption "option details"
                    |> Query.find [ dataPiece "card" ]
                    |> Query.children []
                    |> Query.index 1
                    |> Query.children []
                    |> Expect.all
                        [ Query.index 2 >> Query.has [ class "options" ]
                        , Query.index 3
                            >> Expect.all
                                [ Query.has [ dataPiece "option-details" ]
                                , Query.find [ tag "h3" ] >> Query.has [ exactText "8080" ]
                                , Query.has [ text "Who uses it", text "The old server listened there." ]
                                ]
                        ]
        , test "the parked, focused sample is a parked card the owner is on, with its options, park, field and Use" <|
            \_ ->
                shown
                    |> byCaption "parked, focused"
                    |> Expect.all
                        [ Query.has [ dataPiece "card", dataState "parked", dataPlace "focused" ]
                        , Query.findAll [ class "option" ]
                            >> Expect.all
                                [ Query.count (Expect.equal 2)
                                , Query.index 0 >> Query.has [ text "8080" ]
                                , Query.index 1 >> Query.has [ text "9090" ]
                                ]
                        , controlsRead
                        ]
        , test "the answered, focused sample is a typed answer the owner is on, with park, field and Use" <|
            \_ ->
                shown
                    |> byCaption "answered, focused"
                    |> Expect.all
                        [ Query.has [ dataPiece "card", dataState "answered, typed", dataPlace "focused" ]
                        , Query.find [ class "chip-typed" ] >> Query.has [ text " 7070 ✓" ]
                        , controlsRead
                        ]
        , describe "a press on a new card sample sends the guide's one message, which changes nothing"
            (List.map
                (\( caption, control ) ->
                    test caption <|
                        \_ ->
                            shown
                                |> byCaption caption
                                |> control
                                |> Event.simulate Event.click
                                |> Event.expect ()
                )
                [ ( "not sent yet", firstOption )
                , ( "change refused", firstOption )
                , ( "quote", firstOption )
                , ( "quote, folded", quoteButton )
                , ( "quote, loading", quoteButton )
                , ( "quote, refused", quoteButton )
                , ( "quote, open", quoteButton )
                , ( "option details", firstOption )
                , ( "parked, focused", Query.find [ class "actions" ] >> Query.findAll [ tag "button" ] >> Query.index 0 )
                , ( "answered, focused", Query.find [ class "actions" ] >> Query.findAll [ tag "button" ] >> Query.index 1 )
                ]
            )
        , test "the Stack section holds its seven samples, and the Send section follows it" <|
            \_ ->
                shown
                    |> Query.children []
                    |> Expect.all
                        [ Query.index 4 >> Query.findAll [ tag "figure" ] >> Query.count (Expect.equal 7)
                        , Query.index 5 >> Query.has [ tag "h3", exactText "Send" ]
                        ]
        , describe "a briefing sample is a stack whose source has a title and a briefing that folds after its first paragraph"
            (List.map
                (\( caption, openFolds ) ->
                    test caption <|
                        \_ ->
                            shown
                                |> byCaption caption
                                |> Query.find [ dataPiece "stack" ]
                                |> Query.find [ dataPart "source" ]
                                |> Expect.all
                                    [ Query.findAll [ tag "details", openAttribute ] >> Query.count (Expect.equal openFolds)
                                    , Query.find [ dataPart "briefing" ]
                                        >> Expect.all
                                            [ Query.find [ dataPart "source-name" ] >> Query.has [ exactText "story-1: Ship the cart" ]
                                            , Query.find [ dataPart "first-line" ] >> Query.has [ text "Waiting on the port choice" ]
                                            , Query.find [ dataPart "rest" ] >> Query.has [ text "The cart cannot start without it." ]
                                            , Query.has [ tag "summary" ]
                                            ]
                                    ]
                )
                [ ( "briefing folded", 0 )
                , ( "briefing open", 1 )
                ]
            )
        , test "the waiting, open sample is the long waiting message with its fold open" <|
            \_ ->
                shown
                    |> byCaption "waiting, open"
                    |> Query.find [ dataPiece "stack" ]
                    |> Query.find [ dataPart "waiting" ]
                    |> Expect.all
                        [ Query.findAll [ tag "details", openAttribute ] >> Query.count (Expect.equal 1)
                        , Query.find [ dataPart "waiting-for" ] >> Query.has [ text "waiting: ", text "permission prompt" ]
                        , Query.find [ dataPart "first-line" ] >> Query.has [ text "migration" ]
                        , Query.find [ dataPart "rest" ] >> Query.has [ text "Then the tests." ]
                        ]
        , describe "folding in a new stack sample sends the guide's one message, which changes nothing"
            (List.map
                (\( caption, fold ) ->
                    test caption <|
                        \_ ->
                            shown
                                |> byCaption caption
                                |> fold
                                |> Event.simulate (Event.custom "toggle" (Encode.object [ ( "target", Encode.object [ ( "open", Encode.bool True ) ] ) ]))
                                |> Event.expect ()
                )
                [ ( "briefing folded", Query.find [ dataPart "briefing" ] )
                , ( "briefing open", Query.find [ dataPart "briefing" ] )
                , ( "waiting, open", Query.find [ dataPart "waiting" ] >> Query.find [ tag "details" ] )
                ]
            )
        , test "the Board section holds its four samples, and the Lanes section follows it" <|
            \_ ->
                shown
                    |> Query.children []
                    |> Expect.all
                        [ Query.index 8 >> Query.findAll [ tag "figure" ] >> Query.count (Expect.equal 4)
                        , Query.index 9 >> Query.has [ tag "h3", exactText "Lanes" ]
                        ]
        , describe "a remove sample is a project with its removed line in the place of a stack"
            (List.map
                (\( caption, lines ) ->
                    test caption <|
                        \_ ->
                            shown
                                |> byCaption caption
                                |> Query.find [ dataPiece "board" ]
                                |> Expect.all
                                    [ Query.find [ dataPart "project" ] >> Query.has [ exactText "docket" ]
                                    , Query.hasNot [ dataPiece "stack" ]
                                    , Query.find [ class "board-stacks" ]
                                        >> Query.children []
                                        >> Expect.all
                                            [ Query.count (Expect.equal 1)
                                            , Query.index 0 >> Query.has [ dataPart "removed" ]
                                            ]
                                    , Query.find [ dataPart "removed" ] >> Query.children [] >> linesRead lines
                                    ]
                )
                [ ( "removed", [ "Removed session-a" ] )
                , ( "removed, not sent yet", [ "Removed session-a", "Not sent yet" ] )
                , ( "remove refused", [ "Removed session-a", "Not sent: docket is stopping" ] )
                ]
            )
        , test "the Send section holds its four samples, and the Board section follows it" <|
            \_ ->
                shown
                    |> Query.children []
                    |> Expect.all
                        [ Query.index 6 >> Query.findAll [ tag "figure" ] >> Query.count (Expect.equal 4)
                        , Query.index 7 >> Query.has [ tag "h3", exactText "Board" ]
                        ]
        , test "the sending answers sample is a disabled send button with the spinner, sending two answers" <|
            \_ ->
                shown
                    |> byCaption "sending answers"
                    |> Query.find [ dataPiece "send" ]
                    |> Expect.all
                        [ Query.has [ dataState "sending" ]
                        , Query.find [ tag "button" ]
                            >> Expect.all
                                [ Query.has [ disabledAttribute ]
                                , Query.has [ exactText "Sending 2 answers…" ]
                                , Query.findAll [ class "spinner" ] >> Query.count (Expect.equal 1)
                                ]
                        , Query.hasNot [ dataPart "refused" ]
                        ]
        , test "the send refused sample is a send button with an answer to send, over why it was not sent" <|
            \_ ->
                shown
                    |> byCaption "send refused"
                    |> Query.find [ dataPiece "send" ]
                    |> Expect.all
                        [ Query.has [ dataState "with answers" ]
                        , Query.find [ tag "button" ]
                            >> Expect.all
                                [ Query.has [ exactText "Send 1 answer" ]
                                , Query.hasNot [ disabledAttribute ]
                                , Query.hasNot [ class "spinner" ]
                                ]
                        , Query.find [ dataPart "refused" ] >> Query.has [ exactText "Not sent: docket is stopping" ]
                        ]
        , test "a press on the send refused sample's button sends the guide's one message, which changes nothing" <|
            \_ ->
                shown
                    |> byCaption "send refused"
                    |> Query.find [ tag "button" ]
                    |> Event.simulate Event.click
                    |> Event.expect ()
        , test "the Masthead section holds its five samples, and the Bar section follows it" <|
            \_ ->
                shown
                    |> Query.children []
                    |> Expect.all
                        [ Query.index 12 >> Query.findAll [ tag "figure" ] >> Query.count (Expect.equal 5)
                        , Query.index 13 >> Query.has [ tag "h3", exactText "Bar" ]
                        ]
        , describe "a notifications sample is a masthead whose button says whether they are on, with why a press was refused under it"
            (List.map
                (\( caption, says, refusals ) ->
                    test caption <|
                        \_ ->
                            shown
                                |> byCaption caption
                                |> Query.find [ dataPiece "masthead" ]
                                |> Expect.all
                                    [ Query.findAll [ tag "button" ] >> Query.count (Expect.equal 1)
                                    , Query.find [ dataPart "notify" ] >> Query.has [ tag "button", exactText says ]
                                    , Query.findAll [ dataPart "refused" ] >> linesRead refusals
                                    , Query.hasNot [ dataPart "blocked" ]
                                    ]
                )
                [ ( "notifications off", "Notify me", [] )
                , ( "notifications on", "Notifying this device", [] )
                , ( "notifications refused", "Notify me", [ "Not applied: docket is stopping" ] )
                ]
            )
        , test "the notifications blocked sample is a masthead that says the browser blocks them, with no button" <|
            \_ ->
                shown
                    |> byCaption "notifications blocked"
                    |> Query.find [ dataPiece "masthead" ]
                    |> Expect.all
                        [ Query.find [ dataPart "blocked" ] >> Query.has [ exactText "Notifications are blocked for docket in this browser" ]
                        , Query.findAll [ tag "button" ] >> Query.count (Expect.equal 0)
                        , Query.hasNot [ dataPart "refused" ]
                        ]
        , describe "a press on a notifications sample's button sends the guide's one message, which changes nothing"
            (List.map
                (\caption ->
                    test caption <|
                        \_ ->
                            shown
                                |> byCaption caption
                                |> Query.find [ dataPart "notify" ]
                                |> Event.simulate Event.click
                                |> Event.expect ()
                )
                [ "notifications off", "notifications on", "notifications refused" ]
            )
        , test "the Bar section holds its two samples, and the Reporter section follows it" <|
            \_ ->
                shown
                    |> Query.children []
                    |> Expect.all
                        [ Query.index 14 >> Query.findAll [ tag "figure" ] >> Query.count (Expect.equal 2)
                        , Query.index 15 >> Query.has [ tag "h3", exactText "Reporter" ]
                        ]
        , test "the bar, no counts sample is the whole bar in the flow, its sections and Reports named with no number" <|
            \_ ->
                shown
                    |> byCaption "bar, no counts"
                    |> Query.find [ class "guide-flow" ]
                    |> Query.find [ dataPiece "bar" ]
                    |> Expect.all
                        [ Query.find [ tag "h1" ] >> Query.has [ exactText "Docket" ]
                        , Query.find [ dataPiece "tabs" ]
                            >> Query.findAll [ tag "a" ]
                            >> linesRead [ "Threads", "Work", "Backlog", "Feed" ]
                        , Query.has [ dataPart "keys-hint" ]
                        , Query.find [ dataPiece "start-button" ] >> Query.has [ exactText "Start a session" ]
                        , Query.find [ dataPiece "start-button" ] >> Query.hasNot [ dataPart "unsent" ]
                        , Query.has [ dataPiece "report-button" ]
                        , Query.find [ dataPiece "reports-button" ] >> Query.has [ exactText "Reports" ]
                        ]
        , describe "a press in the bar, no counts sample sends the guide's one message, which changes nothing"
            (List.map
                (\( name, control, press ) ->
                    test name <|
                        \_ ->
                            shown
                                |> byCaption "bar, no counts"
                                |> Query.find [ control ]
                                |> Event.simulate press
                                |> Event.expect ()
                )
                [ ( "on Threads", attribute (Html.Attributes.href "/"), plainPress )
                , ( "on Work", attribute (Html.Attributes.href "/work"), plainPress )
                , ( "on Backlog", attribute (Html.Attributes.href "/backlog"), plainPress )
                , ( "on Feed", attribute (Html.Attributes.href "/feed"), plainPress )
                , ( "on Start a session", dataPiece "start-button", Event.click )
                , ( "on Report", dataPiece "report-button", Event.click )
                , ( "on Reports", dataPiece "reports-button", Event.click )
                ]
            )
        , test "the Reporter section holds its eleven samples, and the Start form section follows it" <|
            \_ ->
                shown
                    |> Query.children []
                    |> Expect.all
                        [ Query.index 16 >> Query.findAll [ tag "figure" ] >> Query.count (Expect.equal 11)
                        , Query.index 17 >> Query.has [ tag "h3", exactText "Start form" ]
                        ]
        , test "the with files sample is a report box in the flow that names its two chosen files" <|
            \_ ->
                shown
                    |> byCaption "with files"
                    |> Query.find [ class "guide-flow" ]
                    |> Query.find [ dataPiece "report-box" ]
                    |> Query.children []
                    |> Query.index 2
                    |> Query.children []
                    |> linesRead [ "screen.png", "server.log" ]
        , test "the not filed, box with text sample is a report box with text over a refused report whose Put back is disabled" <|
            \_ ->
                shown
                    |> byCaption "not filed, box with text"
                    |> Query.find [ class "guide-flow" ]
                    |> Query.find [ dataPiece "report-box" ]
                    |> Expect.all
                        [ Query.has [ dataState "with text" ]
                        , Query.find [ tag "textarea" ] >> Query.has [ attribute (Html.Attributes.value "The Send button is hidden") ]
                        , Query.find [ dataPiece "unsent-reports" ]
                            >> Query.findAll [ dataPart "report" ]
                            >> Expect.all
                                [ Query.count (Expect.equal 1)
                                , Query.index 0 >> Query.find [ dataPart "text" ] >> Query.has [ exactText "The count is off" ]
                                , Query.index 0 >> Query.find [ dataPart "state" ] >> Query.has [ exactText "Not filed: docket is stopping" ]
                                , Query.index 0 >> Query.find [ dataPart "put-back" ] >> Query.has [ exactText "Put back", disabledAttribute ]
                                , Query.index 0 >> Query.find [ dataPart "discard" ] >> Query.has [ exactText "Discard" ]
                                ]
                        ]
        , test "the reports list sample is the list in the flow, three reports not handled yet over one in a bead" <|
            \_ ->
                shown
                    |> byCaption "reports list"
                    |> Query.find [ class "guide-flow" ]
                    |> Query.find [ dataPiece "reports-list" ]
                    |> Expect.all
                        [ Query.findAll [ dataPart "group" ] >> Query.count (Expect.equal 2)
                        , Query.find [ dataPart "group", dataState "unhandled" ]
                            >> Expect.all
                                [ Query.find [ dataPart "heading" ] >> Query.has [ exactText "Not handled yet (3)" ]
                                , Query.findAll [ dataPart "report" ]
                                    >> Expect.all
                                        [ Query.count (Expect.equal 3)
                                        , Query.index 0 >> Query.find [ dataPart "text" ] >> Query.has [ exactText "The Send button is hidden" ]
                                        , Query.index 1 >> Query.find [ dataPart "files" ] >> Query.has [ exactText "screen.png, server.log" ]
                                        , Query.index 1 >> Query.hasNot [ dataPart "text" ]
                                        , Query.index 2 >> Query.find [ dataPart "lost" ] >> Query.has [ exactText "its text is no longer in docket's log files" ]
                                        ]
                                , Query.hasNot [ dataPart "bead" ]
                                ]
                        , Query.find [ dataPart "group", dataState "in-bead" ]
                            >> Expect.all
                                [ Query.find [ dataPart "heading" ] >> Query.has [ exactText "In a bead (1)" ]
                                , Query.findAll [ dataPart "report" ] >> Query.count (Expect.equal 1)
                                , Query.find [ dataPart "bead" ] >> Query.find [ dataPart "bead-link" ] >> Query.has [ exactText "dk-12" ]
                                , Query.find [ dataPart "title" ] >> Query.has [ exactText "Show the cart total" ]
                                , Query.find [ dataPart "status" ] >> Query.has [ exactText "open" ]
                                ]
                        ]
        , test "the reports list, empty sample is the list in the flow saying there are no open reports" <|
            \_ ->
                shown
                    |> byCaption "reports list, empty"
                    |> Query.find [ class "guide-flow" ]
                    |> Query.find [ dataPiece "reports-list" ]
                    |> Expect.all
                        [ Query.has [ exactText "No open reports" ]
                        , Query.hasNot [ dataPart "group" ]
                        , Query.find [ dataPart "close" ] >> Query.has [ exactText "Close" ]
                        ]
        , describe "what a new reporter sample can send is the guide's one message, which changes nothing"
            (List.map
                (\( name, ( caption, part ), sent ) ->
                    test name <|
                        \_ ->
                            shown
                                |> byCaption caption
                                |> Query.find [ dataPart part ]
                                |> Event.simulate sent
                                |> Event.expect ()
                )
                [ ( "typing in the box with files", ( "with files", "text" ), Event.input "more" )
                , ( "File on the box with files", ( "with files", "file" ), Event.click )
                , ( "Cancel on the box with files", ( "with files", "cancel" ), Event.click )
                , ( "Discard on the refused report", ( "not filed, box with text", "discard" ), Event.click )
                , ( "Close on the reports list", ( "reports list", "close" ), Event.click )
                , ( "the bead link on the reports list", ( "reports list", "bead-link" ), Event.click )
                , ( "Close on the empty reports list", ( "reports list, empty", "close" ), Event.click )
                ]
            )
        , test "the Start form section holds its eight samples, and the Keycap section follows it" <|
            \_ ->
                shown
                    |> Query.children []
                    |> Expect.all
                        [ Query.index 18 >> Query.findAll [ tag "figure" ] >> Query.count (Expect.equal 8)
                        , Query.index 19 >> Query.has [ tag "h3", exactText "Keycap" ]
                        ]
        , test "the start button, not sent yet sample is the start button marked as not sent yet" <|
            \_ ->
                shown
                    |> byCaption "start button, not sent yet"
                    |> Query.find [ dataPiece "start-button" ]
                    |> Expect.all
                        [ Query.has [ text "Start a session" ]
                        , Query.find [ dataPart "unsent" ] >> Query.has [ exactText "Not sent yet" ]
                        ]
        , describe "a start form sample is a start box in a form of its own, in the flow, with one mode chosen of both"
            (List.map
                (\caption ->
                    test caption <|
                        \_ ->
                            shown
                                |> byCaption caption
                                |> Query.find [ class "guide-flow" ]
                                |> Expect.all
                                    [ Query.findAll [ tag "form" ] >> Query.count (Expect.equal 1)
                                    , Query.find [ tag "form" ]
                                        >> Query.find [ dataPiece "start-box" ]
                                        >> Expect.all
                                            [ Query.findAll [ radio "start-mode" ]
                                                >> Query.count (Expect.equal 2)
                                            , Query.findAll [ radio "start-mode", isChecked ]
                                                >> Query.count (Expect.equal 1)
                                            , Query.has [ exactText "auto" ]
                                            , Query.has [ exactText "bypassPermissions" ]
                                            , Query.find [ dataPart "submit" ] >> Query.has [ exactText "Start" ]
                                            , Query.find [ dataPart "close" ] >> Query.has [ exactText "Close" ]
                                            ]
                                    ]
                )
                startForms
            )
        , describe "a start form sample that offers projects offers docket and shop, with docket chosen"
            (List.map
                (\caption ->
                    test caption <|
                        \_ ->
                            shown
                                |> byCaption caption
                                |> Expect.all
                                    [ Query.findAll [ radio "start-project" ]
                                        >> Expect.all
                                            [ Query.count (Expect.equal 2)
                                            , Query.index 0 >> Query.has [ attribute (Html.Attributes.value "docket"), isChecked ]
                                            , Query.index 1 >> Query.has [ attribute (Html.Attributes.value "shop") ]
                                            ]
                                    , Query.findAll [ radio "start-project", isChecked ] >> Query.count (Expect.equal 1)
                                    , Query.has [ exactText "docket" ]
                                    , Query.has [ exactText "shop" ]
                                    ]
                )
                [ "start form", "start form, not sent yet", "start form, refused", "start form, earlier start refused" ]
            )
        , test "the start form sample holds the first prompt and nothing disabled, marked or refused" <|
            \_ ->
                shown
                    |> byCaption "start form"
                    |> Expect.all
                        [ Query.find [ tag "textarea" ] >> Query.has [ attribute (Html.Attributes.value "Fix the fonts") ]
                        , Query.findAll [ disabledAttribute ] >> Query.count (Expect.equal 0)
                        , Query.hasNot [ dataPart "unsent" ]
                        , Query.hasNot [ dataPart "refused" ]
                        , Query.hasNot [ dataPart "held" ]
                        ]
        , test "the start form, not sent yet sample is marked, with its choices, prompt and Start disabled and Close not" <|
            \_ ->
                shown
                    |> byCaption "start form, not sent yet"
                    |> Expect.all
                        [ Query.find [ dataPart "unsent" ] >> Query.has [ exactText "Not sent yet" ]
                        , Query.findAll [ tag "input", disabledAttribute ] >> Query.count (Expect.equal 4)
                        , Query.find [ tag "textarea" ] >> Query.has [ attribute (Html.Attributes.value "Fix the fonts"), disabledAttribute ]
                        , Query.find [ dataPart "submit" ] >> Query.has [ disabledAttribute ]
                        , Query.find [ dataPart "close" ] >> Query.hasNot [ disabledAttribute ]
                        ]
        , test "the start form, refused sample reads why" <|
            \_ ->
                shown
                    |> byCaption "start form, refused"
                    |> Expect.all
                        [ Query.find [ dataPart "refused" ] >> Query.has [ exactText "docket is stopping" ]
                        , Query.findAll [ disabledAttribute ] >> Query.count (Expect.equal 0)
                        ]
        , test "the start form, no projects sample reads why there are none to choose" <|
            \_ ->
                shown
                    |> byCaption "start form, no projects"
                    |> Expect.all
                        [ Query.findAll [ radio "start-project" ] >> Query.count (Expect.equal 0)
                        , Query.find [ tag "fieldset", containing [ tag "legend", exactText "Project" ] ]
                            >> Query.has [ class "refused", exactText "docket is stopping" ]
                        ]
        , describe "a start form on beads names their project and offers no choice of one"
            (List.map
                (\( caption, disabledStarts ) ->
                    test caption <|
                        \_ ->
                            shown
                                |> byCaption caption
                                |> Expect.all
                                    [ Query.find [ dataPart "project" ] >> Query.has [ exactText "shop" ]
                                    , Query.findAll [ radio "start-project" ] >> Query.count (Expect.equal 0)
                                    , Query.findAll [ dataPart "submit", disabledAttribute ] >> Query.count (Expect.equal disabledStarts)
                                    ]
                )
                [ ( "start form, on beads", 0 )
                , ( "start form, no bead left", 1 )
                ]
            )
        , test "the start form, earlier start refused sample reads which start was refused and why" <|
            \_ ->
                shown
                    |> byCaption "start form, earlier start refused"
                    |> Query.find [ dataPart "held" ]
                    |> Query.has [ exactText "A start in shop was refused: docket is stopping" ]
        , describe "submitting a start form sample sends the guide's one message and keeps the browser from loading a page"
            (List.map
                (\caption ->
                    test caption <|
                        \_ ->
                            shown
                                |> byCaption caption
                                |> Query.find [ tag "form" ]
                                |> Event.simulate Event.submit
                                |> Expect.all [ Event.expect (), Event.expectPreventDefault ]
                )
                startForms
            )
        , describe "what a new start sample can send is the guide's one message, which changes nothing"
            (List.map
                (\( name, ( caption, control ), sent ) ->
                    test name <|
                        \_ ->
                            shown
                                |> byCaption caption
                                |> Query.find control
                                |> Event.simulate sent
                                |> Event.expect ()
                )
                [ ( "the start button", ( "start button, not sent yet", [ dataPiece "start-button" ] ), Event.click )
                , ( "picking a project", ( "start form", [ radio "start-project", attribute (Html.Attributes.value "shop") ] ), Event.click )
                , ( "picking a mode", ( "start form", [ radio "start-mode", attribute (Html.Attributes.value "bypassPermissions") ] ), Event.click )
                , ( "typing the first prompt", ( "start form", [ tag "textarea" ] ), Event.input "more" )
                , ( "Start", ( "start form", [ dataPart "submit" ] ), Event.click )
                , ( "Close", ( "start form", [ dataPart "close" ] ), Event.click )
                ]
            )
        , test "the Key list section holds its three samples, and the Bead panel section follows it" <|
            \_ ->
                shown
                    |> Query.children []
                    |> Expect.all
                        [ Query.index 22 >> Query.findAll [ tag "figure" ] >> Query.count (Expect.equal 3)
                        , Query.index 23 >> Query.has [ tag "h3", exactText "Bead panel" ]
                        ]
        , describe "a threadless key list sample is the list in the flow with only the keys that work there"
            (List.map
                (\( caption, groups ) ->
                    test caption <|
                        \_ ->
                            shown
                                |> byCaption caption
                                |> Query.find [ class "guide-flow" ]
                                |> Query.find [ dataPiece "key-list" ]
                                |> Query.findAll [ dataPart "group" ]
                                |> Expect.all
                                    (Query.count (Expect.equal (List.length groups))
                                        :: List.indexedMap (\index group -> Query.index index >> groupReads group) groups
                                    )
                )
                [ ( "key list, no threads", [ onThePageWithoutThreads ] )
                , ( "key list, beads"
                  , [ onThePageWithoutThreads
                    , ( "On a bead", [ ( "j", "next bead" ), ( "k", "previous bead" ), ( "p", "priority" ) ] )
                    ]
                  )
                ]
            )
        , describe "Close on a threadless key list sample sends the guide's one message, which changes nothing"
            (List.map
                (\caption ->
                    test caption <|
                        \_ ->
                            shown
                                |> byCaption caption
                                |> Query.find [ dataPart "close" ]
                                |> Event.simulate Event.click
                                |> Event.expect ()
                )
                [ "key list, no threads", "key list, beads" ]
            )
        , test "the Bead panel section holds its fifteen samples, and the Started stack section follows it" <|
            \_ ->
                shown
                    |> Query.children []
                    |> Expect.all
                        [ Query.index 24 >> Query.findAll [ tag "figure" ] >> Query.count (Expect.equal 15)
                        , Query.index 25 >> Query.has [ tag "h3", exactText "Started stack" ]
                        ]
        , describe "a loading sample is a panel in the flow holding what was asked for and Close, nothing else"
            (List.map
                (\( caption, ( piece, part ), asked ) ->
                    test caption <|
                        \_ ->
                            shown
                                |> byCaption caption
                                |> Query.find [ class "guide-flow" ]
                                |> Query.find [ dataPiece piece ]
                                |> Expect.all
                                    [ Query.has [ dataState "loading" ]
                                    , Query.children [] >> Query.count (Expect.equal 1)
                                    , Query.children []
                                        >> Query.index 0
                                        >> Query.children []
                                        >> Expect.all
                                            [ Query.count (Expect.equal 2)
                                            , Query.index 0 >> Query.has [ dataPart part, exactText asked ]
                                            , Query.index 1 >> Query.has [ dataPart "close", exactText "Close" ]
                                            ]
                                    ]
                )
                [ ( "bead loading", ( "bead-panel", "id" ), "sh-12" )
                , ( "file loading", ( "file-panel", "path" ), "notes.txt" )
                ]
            )
        , test "the bead, every text sample is a shown bead in the flow with a description, a design, acceptance criteria and notes" <|
            \_ ->
                shown
                    |> byCaption "bead, every text"
                    |> Query.find [ class "guide-flow" ]
                    |> Query.find [ dataPiece "bead-panel" ]
                    |> Expect.all
                        [ Query.has [ dataState "shown" ]
                        , Query.find [ dataPart "description" ] >> Query.has [ exactText "Carts are kept a day." ]
                        , Query.find [ dataPart "design" ] >> Query.has [ exactText "The server keeps the cart." ]
                        , Query.find [ dataPart "acceptance-criteria" ] >> Query.has [ exactText "A reload keeps the cart." ]
                        , Query.find [ dataPart "notes" ] >> Query.has [ exactText "The owner picked one day." ]
                        ]
        , describe "Close on a new bead panel section sample sends the guide's one message, which changes nothing"
            (List.map
                (\caption ->
                    test caption <|
                        \_ ->
                            shown
                                |> byCaption caption
                                |> Query.find [ dataPart "close" ]
                                |> Event.simulate Event.click
                                |> Event.expect ()
                )
                [ "bead loading", "file loading", "bead, every text" ]
            )
        , test "the Started stack section holds its nine samples, and the Work section follows it" <|
            \_ ->
                shown
                    |> Query.children []
                    |> Expect.all
                        [ Query.index 26 >> Query.findAll [ tag "figure" ] >> Query.count (Expect.equal 9)
                        , Query.index 27 >> Query.has [ tag "h3", exactText "Work" ]
                        ]
        , test "the started by the scheduler sample is a started stack that names the bead it was started for" <|
            \_ ->
                shown
                    |> byCaption "started by the scheduler"
                    |> Query.find [ dataPiece "stack" ]
                    |> Query.find [ dataPart "started" ]
                    |> Expect.all
                        [ Query.find [ dataPart "started-label" ] >> Query.has [ exactText "started by the scheduler for dk-12" ]
                        , Query.hasNot [ dataPart "landing" ]
                        ]
        , test "the started, landing sample is a started stack that reads landing" <|
            \_ ->
                shown
                    |> byCaption "started, landing"
                    |> Query.find [ dataPiece "stack" ]
                    |> Query.find [ dataPart "started" ]
                    |> Expect.all
                        [ Query.find [ dataPart "started-label" ] >> Query.has [ exactText "started by docket" ]
                        , Query.find [ dataPart "landing" ] >> Query.has [ exactText "landing" ]
                        ]
        , test "the ended sample is a stack marked as ended" <|
            \_ ->
                shown
                    |> byCaption "ended"
                    |> Query.find [ dataPiece "stack" ]
                    |> Query.find [ dataPart "session-mark" ]
                    |> Expect.all
                        [ Query.has [ exactText "ended" ]
                        , Query.findAll [ tag "button" ] >> Query.count (Expect.equal 0)
                        ]
        , test "the replaced sample is a stack marked with the session that replaced it, its name a button" <|
            \_ ->
                shown
                    |> byCaption "replaced"
                    |> Query.find [ dataPiece "stack" ]
                    |> Query.find [ dataPart "session-mark" ]
                    |> Expect.all
                        [ Query.has [ exactText "replaced by " ]
                        , Query.find [ dataPart "successor" ] >> Query.has [ tag "button", exactText "session-b" ]
                        ]
        , test "the replaced, nowhere to go sample is marked with the same name and no button" <|
            \_ ->
                shown
                    |> byCaption "replaced, nowhere to go"
                    |> Query.find [ dataPiece "stack" ]
                    |> Query.find [ dataPart "session-mark" ]
                    |> Expect.all
                        [ Query.has [ exactText "replaced by session-b" ]
                        , Query.findAll [ tag "button" ] >> Query.count (Expect.equal 0)
                        ]
        , test "the remove asked sample is a stack asking whether to remove its session, with Yes and No" <|
            \_ ->
                shown
                    |> byCaption "remove asked"
                    |> Query.find [ dataPiece "stack" ]
                    |> Query.find [ dataPart "remove-question" ]
                    |> Expect.all
                        [ Query.has [ exactText "Remove session-a from the docket?" ]
                        , Query.findAll [ tag "button" ] >> linesRead [ "Yes", "No" ]
                        ]
        , describe "what a new started stack sample can send is the guide's one message, which changes nothing"
            (List.map
                (\( name, caption, control ) ->
                    test name <|
                        \_ ->
                            shown
                                |> byCaption caption
                                |> control
                                |> Event.simulate Event.click
                                |> Event.expect ()
                )
                [ ( "Send on started by the scheduler", "started by the scheduler", sendButton )
                , ( "Send on started, landing", "started, landing", sendButton )
                , ( "Send on ended", "ended", sendButton )
                , ( "Send on replaced", "replaced", sendButton )
                , ( "Send on replaced, nowhere to go", "replaced, nowhere to go", sendButton )
                , ( "Send on remove asked", "remove asked", sendButton )
                , ( "Remove on started by the scheduler", "started by the scheduler", Query.find [ dataPart "remove" ] )
                , ( "Remove on started, landing", "started, landing", Query.find [ dataPart "remove" ] )
                , ( "Remove on ended", "ended", Query.find [ dataPart "remove" ] )
                , ( "Remove on replaced", "replaced", Query.find [ dataPart "remove" ] )
                , ( "Remove on replaced, nowhere to go", "replaced, nowhere to go", Query.find [ dataPart "remove" ] )
                , ( "the successor's name", "replaced", Query.find [ dataPart "successor" ] )
                , ( "Yes", "remove asked", answerButton 0 )
                , ( "No", "remove asked", answerButton 1 )
                ]
            )
        ]


holds : ( String, List Test.Html.Selector.Selector ) -> Test
holds ( name, selectors ) =
    test name <|
        \_ ->
            shown
                |> byCaption "markdown"
                |> Query.findAll selectors
                |> Query.count (Expect.atLeast 1)


shown : Query.Single ()
shown =
    Guide.view () |> Query.fromHtml


byCaption : String -> Query.Single msg -> Query.Single msg
byCaption caption =
    Query.find [ tag "figure", sampleNamed caption ]


feedSample : Query.Single ()
feedSample =
    shown |> Query.find [ sampleNamed "feed" ]


disabledAttribute : Test.Html.Selector.Selector
disabledAttribute =
    attribute (Html.Attributes.disabled True)


entryReads : String -> Test.Html.Selector.Selector -> Query.Single msg -> Expect.Expectation
entryReads title words =
    Expect.all
        [ Query.find [ dataPart "title" ] >> Query.has [ exactText title ]
        , Query.find [ dataPart "about" ]
            >> Query.findAll [ tag "span" ]
            >> Expect.all
                [ Query.count (Expect.equal 3)
                , Query.index 0 >> Query.has [ exactText "Shop dispatch" ]
                , Query.index 1 >> Query.has [ exactText "shop" ]
                , Query.index 2 >> Query.has [ exactText "15:34" ]
                ]
        , Query.findAll [ dataPart "rich-text" ] >> Query.index 1 >> Query.has [ words ]
        , Query.find [ dataPart "mark-read" ]
            >> Query.has
                [ tag "button"
                , attribute (Html.Attributes.attribute "aria-label" ("Mark read " ++ title))
                , exactText "Mark read"
                ]
        ]


expanded : String -> Test.Html.Selector.Selector
expanded value =
    attribute (Html.Attributes.attribute "aria-expanded" value)


quoteReads : Query.Single msg -> Expect.Expectation
quoteReads =
    Expect.all
        [ Query.find [ dataPart "follows-question" ] >> Query.has [ exactText "Which database?" ]
        , Query.find [ dataPart "follows-answer" ] >> Query.has [ exactText "SQLite" ]
        ]


controlsRead : Query.Single msg -> Expect.Expectation
controlsRead =
    Query.find [ class "actions" ]
        >> Expect.all
            [ Query.findAll [ tag "button" ]
                >> Expect.all
                    [ Query.count (Expect.equal 2)
                    , Query.index 0 >> Query.has [ text "park" ]
                    , Query.index 1 >> Query.has [ exactText "Use" ]
                    ]
            , Query.has [ tag "textarea" ]
            , Query.findAll [ disabledAttribute ] >> Query.count (Expect.equal 0)
            ]


firstOption : Query.Single msg -> Query.Single msg
firstOption =
    Query.findAll [ class "option" ] >> Query.index 0


quoteButton : Query.Single msg -> Query.Single msg
quoteButton =
    Query.find [ class "follows-press" ]


linesRead : List String -> Query.Multiple msg -> Expect.Expectation
linesRead lines =
    Expect.all
        (Query.count (Expect.equal (List.length lines))
            :: List.indexedMap (\index line -> Query.index index >> Query.has [ exactText line ]) lines
        )


{-| The guide's children after its title: for each section its heading, then
the block under it, known by something it holds.
-}
sectionsAre : List ( String, Test.Html.Selector.Selector ) -> Query.Multiple msg -> Expect.Expectation
sectionsAre sections =
    Expect.all
        (Query.count (Expect.equal (1 + 2 * List.length sections))
            :: List.concat
                (List.indexedMap
                    (\index ( heading, held ) ->
                        [ Query.index (1 + 2 * index) >> Query.has [ tag "h3", exactText heading ]
                        , Query.index (2 + 2 * index) >> Query.has [ held ]
                        ]
                    )
                    sections
                )
        )


{-| A click the page takes itself: the main button with no modifier held.
-}
plainPress : ( String, Encode.Value )
plainPress =
    Event.custom "click"
        (Encode.object
            (( "button", Encode.int 0 )
                :: List.map (\key -> ( key, Encode.bool False )) [ "ctrlKey", "metaKey", "shiftKey", "altKey" ]
            )
        )


startForms : List String
startForms =
    [ "start form"
    , "start form, not sent yet"
    , "start form, refused"
    , "start form, no projects"
    , "start form, on beads"
    , "start form, no bead left"
    , "start form, earlier start refused"
    ]


radio : String -> Test.Html.Selector.Selector
radio group =
    Test.Html.Selector.all [ tag "input", attribute (Html.Attributes.type_ "radio"), attribute (Html.Attributes.name group) ]


isChecked : Test.Html.Selector.Selector
isChecked =
    attribute (Html.Attributes.checked True)


onThePageWithoutThreads : ( String, List ( String, String ) )
onThePageWithoutThreads =
    ( "On the page", [ ( "~", "report" ), ( "?", "keys" ), ( "Esc", "close" ) ] )


{-| A key list's group: its heading, then a row for each key and its meaning.
-}
groupReads : ( String, List ( String, String ) ) -> Query.Single msg -> Expect.Expectation
groupReads ( heading, rows ) =
    Expect.all
        [ Query.find [ tag "h3" ] >> Query.has [ exactText heading ]
        , Query.findAll [ dataPart "row" ]
            >> Expect.all
                (Query.count (Expect.equal (List.length rows))
                    :: List.indexedMap
                        (\index ( key, meaning ) ->
                            Query.index index
                                >> Expect.all
                                    [ Query.find [ dataPiece "keycap" ] >> Query.has [ exactText key ]
                                    , Query.has [ exactText (" " ++ meaning) ]
                                    ]
                        )
                        rows
                )
        ]


sendButton : Query.Single msg -> Query.Single msg
sendButton =
    Query.find [ dataPiece "send" ] >> Query.find [ tag "button" ]


{-| Yes, then No, under the question about removing a session.
-}
answerButton : Int -> Query.Single msg -> Query.Single msg
answerButton index =
    Query.find [ dataPart "remove-question" ] >> Query.findAll [ tag "button" ] >> Query.index index


sample : Int -> String -> Query.Multiple () -> Expect.Expectation
sample index name =
    Query.index index
        >> Expect.all
            [ Query.has [ attribute (Html.Attributes.attribute "data-sample" name) ]
            , Query.find [ tag "figcaption" ] >> Query.has [ exactText name ]
            ]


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
    Query.findAll [ dataPiece "card" ]
        >> Expect.all
            [ Query.index 0 >> Query.has [ dataState "answered, picked" ]
            , Query.index 1 >> Query.has [ dataState "open" ]
            , Query.index 2 >> Query.has [ dataState "open" ]
            ]


sampleNamed : String -> Test.Html.Selector.Selector
sampleNamed name =
    attribute (Html.Attributes.attribute "data-sample" name)
