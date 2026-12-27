module PieceTest exposing (suite)

import Board
import Expect
import Fixtures exposing (emptyBoard, emptyDetail)
import Html
import Html.Attributes
import Json.Decode as Decode
import Json.Encode as Encode
import Keys
import Main
import Outbox
import Piece exposing (Activity(..), Answer(..), Place(..))
import RichText
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, class, containing, exactText, id, tag, text)


type Msg
    = PickedMsg String
    | ParkedMsg
    | TypedMsg String
    | UsedMsg
    | EnteredMsg
    | ShiftPressedMsg
    | ShiftReleasedMsg
    | ToggledMsg String Bool
    | SentMsg
    | OpenedMsg
    | FilesMsg (List Outbox.Attachment)
    | DraggedOverMsg
    | CancelledMsg
    | FocusedMsg
    | ChipMsg
    | FieldFocusedMsg
    | FieldBlurredMsg
    | BeadMsg
    | KeyListClosedMsg


suite : Test
suite =
    describe "Piece"
        [ cardSuite
        , keycapSuite
        , keycapSuiteStacks
        , sendSuite
        , stackSuite
        , stackWaitingSuite
        , stackCountSuite
        , boardSuite
        , lanesSuite
        , mastheadSuite
        , reportButtonSuite
        , reportBoxSuite
        , shiftSuite
        , noticeSuite
        , keyListSuite
        , keysHintSuite
        ]


cardSuite : Test
cardSuite =
    describe "Piece.card"
        [ test "an open card is data-piece card, data-state open and data-place none" <|
            \_ ->
                cardIn Open
                    |> Query.has
                        [ attribute (Html.Attributes.attribute "data-piece" "card")
                        , attribute (Html.Attributes.attribute "data-state" "open")
                        , attribute (Html.Attributes.attribute "data-place" "none")
                        ]
        , test "an open card of no kind has no Answered label and no tag" <|
            \_ ->
                cardIn Open
                    |> Expect.all
                        [ Query.hasNot [ text "Answered" ]
                        , Query.hasNot [ part "tag" ]
                        ]
        , test "the position is shown before the question" <|
            \_ ->
                cardIn Open
                    |> Query.has [ text "2", text "Which port?" ]
        , test "the question, the recommendation and the why are shown" <|
            \_ ->
                cardIn Open
                    |> Expect.all
                        [ Query.find [ part "question" ] >> Query.has [ text "Which port?" ]
                        , Query.has [ text "Use 8080" ]
                        , Query.has [ text "It is free on every machine." ]
                        ]
        , test "the options are buttons, the first followed by (suggested)" <|
            \_ ->
                cardIn Open
                    |> Query.find [ class "options" ]
                    |> Query.findAll [ tag "button" ]
                    |> optionsRead
        , test "the park and Use buttons and the field with its placeholder are shown" <|
            \_ ->
                cardIn Open
                    |> actionsRead
        , test "pressing an option sends onPick with the option text" <|
            \_ ->
                cardIn Open
                    |> Query.find [ tag "button", containing [ text "9090" ] ]
                    |> Event.simulate Event.click
                    |> Event.expect (PickedMsg "9090")
        , test "pressing park sends onPark" <|
            \_ ->
                cardIn Open
                    |> Query.find [ tag "button", containing [ text "park" ] ]
                    |> Event.simulate Event.click
                    |> Event.expect ParkedMsg
        , test "pressing Use sends onUse" <|
            \_ ->
                cardIn Open
                    |> Query.find [ tag "button", containing [ text "Use" ] ]
                    |> Event.simulate Event.click
                    |> Event.expect UsedMsg
        , test "typing in the field sends onType with the text" <|
            \_ ->
                cardIn Open
                    |> Query.find [ tag "textarea" ]
                    |> Event.simulate (Event.input "7070")
                    |> Event.expect (TypedMsg "7070")
        , test "focusin on the card sends onFocus" <|
            \_ ->
                cardIn Open
                    |> Event.simulate (Event.custom "focusin" (Encode.object []))
                    |> Event.expect FocusedMsg
        , test "focus on the answer field sends onFieldFocus" <|
            \_ ->
                cardIn Open
                    |> Query.find [ tag "textarea" ]
                    |> Event.simulate (Event.custom "focus" (Encode.object []))
                    |> Event.expect FieldFocusedMsg
        , test "blur on the answer field sends onFieldBlur" <|
            \_ ->
                cardIn Open
                    |> Query.find [ tag "textarea" ]
                    |> Event.simulate (Event.custom "blur" (Encode.object []))
                    |> Event.expect FieldBlurredMsg
        , test "the card's article carries the id card- and the card's id" <|
            \_ ->
                cardIn Open
                    |> Query.has [ tag "article", id "card-c1" ]
        , test "pressing Enter in the field sends onEnter" <|
            \_ ->
                cardIn Open
                    |> Query.find [ tag "textarea" ]
                    |> Event.simulate (Event.custom "keydown" (Encode.object [ ( "key", Encode.string "Enter" ), ( "shiftKey", Encode.bool False ) ]))
                    |> Event.expect EnteredMsg
        , test "Shift+Enter in the answer field sends nothing" <|
            \_ ->
                cardIn Open
                    |> Query.find [ tag "textarea" ]
                    |> Event.simulate (keydown "Enter" True)
                    |> Event.toResult
                    |> Result.toMaybe
                    |> Expect.equal Nothing
        , describe "Enter in the answer field with a modifier"
            (List.map
                (\( modName, mods ) ->
                    test ("Ctrl, Meta or Alt submits: " ++ modName) <|
                        \_ ->
                            cardIn Open
                                |> Query.find [ tag "textarea" ]
                                |> Event.simulate (keydownWith "Enter" mods)
                                |> Event.expect EnteredMsg
                )
                [ ( "Ctrl", { noMods | ctrl = True } )
                , ( "Meta", { noMods | meta = True } )
                , ( "Alt", { noMods | alt = True } )
                ]
                ++ List.map
                    (\( modName, mods ) ->
                        test ("stays a new line: " ++ modName) <|
                            \_ ->
                                cardIn Open
                                    |> Query.find [ tag "textarea" ]
                                    |> Event.simulate (keydownWith "Enter" mods)
                                    |> Event.toResult
                                    |> Result.toMaybe
                                    |> Expect.equal Nothing
                    )
                    [ ( "Shift", { noMods | shift = True } )
                    , ( "Ctrl+Shift", { noMods | shift = True, ctrl = True } )
                    ]
            )
        , describe "the text in the field"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            cardTyped row.typed row.place
                                |> Query.find [ tag "textarea" ]
                                |> Query.has [ attribute (Html.Attributes.value row.want) ]
                )
                [ { name = "is the typed text when the place is not typing", typed = "retry twice", place = NoPlace, want = "retry twice" }
                , { name = "is the text of the place typing, over the typed text", typed = "retry twice", place = Typing "retry", want = "retry" }
                , { name = "is the text of the place typing with no typed text", typed = "", place = Typing "Retry twice, then flag", want = "Retry twice, then flag" }
                , { name = "is the text of the place typing while the card's shape is held during a press", typed = "", place = Held { folded = False, controls = True, typed = Nothing } (Typing "ma"), want = "ma" }
                ]
            )
        , describe "answered, picked"
            [ test "the card is in state answered, picked" <|
                \_ ->
                    cardIn (Picked "9090")
                        |> Query.has [ attribute (Html.Attributes.attribute "data-state" "answered, picked") ]
            , test "the picked option is a chip with a tick after its text" <|
                \_ ->
                    cardIn (Picked "9090")
                        |> Query.find [ tag "button", class "option-picked" ]
                        |> Query.has [ text "9090 ✓" ]
            , test "the other options are dimmed and carry no tick" <|
                \_ ->
                    cardIn (Picked "9090")
                        |> Query.find [ tag "button", containing [ text "8080" ] ]
                        |> Expect.all
                            [ Query.has [ class "option-dimmed" ]
                            , Query.hasNot [ text "✓" ]
                            ]
            , test "the label Answered follows the question" <|
                \_ ->
                    cardIn (Picked "9090")
                        |> Query.has [ text "Answered" ]
            ]
        , describe "answered, typed"
            [ test "the card is in state answered, typed" <|
                \_ ->
                    cardIn (Typed "7070")
                        |> Query.has [ attribute (Html.Attributes.attribute "data-state" "answered, typed") ]
            , test "no option is picked or dimmed" <|
                \_ ->
                    cardIn (Typed "7070")
                        |> Expect.all
                            [ Query.hasNot [ class "option-picked" ]
                            , Query.hasNot [ class "option-dimmed" ]
                            ]
            , test "the chip reads Typed, then the answer, then a tick" <|
                \_ ->
                    cardIn (Typed "7070")
                        |> Query.find [ class "chip-typed" ]
                        |> Expect.all
                            [ Query.has [ text "Typed" ]
                            , Query.has [ text "7070 ✓" ]
                            ]
            , test "a click on the chip sends onChip and goes on to the card" <|
                \_ ->
                    cardIn (Typed "7070")
                        |> Query.find [ class "chip-typed" ]
                        |> Event.simulate Event.click
                        |> Expect.all
                            [ Event.expect ChipMsg
                            , Event.expectNotStopPropagation
                            ]
            , test "the label Answered is shown" <|
                \_ ->
                    cardIn (Typed "7070")
                        |> Query.has [ text "Answered" ]
            ]
        , describe "parked"
            [ test "the card is in state parked" <|
                \_ ->
                    cardIn Parked
                        |> Query.has [ attribute (Html.Attributes.attribute "data-state" "parked") ]
            , test "the tag reads parked" <|
                \_ ->
                    cardIn Parked
                        |> Query.find [ part "tag" ]
                        |> Query.has [ text "parked" ]
            , test "the question is struck through" <|
                \_ ->
                    cardIn Parked
                        |> Query.find [ part "question" ]
                        |> Query.has [ class "question-parked" ]
            ]
        , describe "place"
            [ test "a focused card is open, data-place focused and has no tag" <|
                \_ ->
                    cardPlaced Focused
                        |> Expect.all
                            [ Query.has
                                [ attribute (Html.Attributes.attribute "data-state" "open")
                                , attribute (Html.Attributes.attribute "data-place" "focused")
                                ]
                            , Query.hasNot [ part "tag" ]
                            ]
            , test "a typing card is data-place typing, tagged Typing and not Start here" <|
                \_ ->
                    cardPlaced (Typing "Retry twice, then flag")
                        |> Expect.all
                            [ Query.has
                                [ attribute (Html.Attributes.attribute "data-state" "open")
                                , attribute (Html.Attributes.attribute "data-place" "typing")
                                ]
                            , Query.find [ part "tag" ] >> Query.has [ exactText "Typing" ]
                            , Query.findAll [ part "tag" ] >> Query.count (Expect.equal 1)
                            ]
            , test "a start here card is data-place start here and tagged Start here" <|
                \_ ->
                    cardPlaced StartHere
                        |> Expect.all
                            [ Query.has
                                [ attribute (Html.Attributes.attribute "data-state" "open")
                                , attribute (Html.Attributes.attribute "data-place" "start here")
                                ]
                            , Query.find [ part "tag" ] >> Query.has [ exactText "Start here" ]
                            , Query.findAll [ part "tag" ] >> Query.count (Expect.equal 1)
                            ]
            ]
        , describe "details"
            [ test "a detail is a details element with its title as summary and its body" <|
                \_ ->
                    cardIn Open
                        |> Query.find [ tag "details" ]
                        |> Expect.all
                            [ Query.has [ tag "summary", text "Today" ]
                            , Query.has [ text "We use 4747." ]
                            ]
            , test "a detail the details function says is closed has no open attribute" <|
                \_ ->
                    cardIn Open
                        |> Query.find [ tag "details" ]
                        |> Query.hasNot [ attribute (Html.Attributes.attribute "open" "") ]
            , test "a detail the details function says is open has the open attribute" <|
                \_ ->
                    cardWith (\_ -> True) Open
                        |> Query.find [ tag "details" ]
                        |> Query.has [ attribute (Html.Attributes.attribute "open" "") ]
            , test "toggling a detail sends onToggle with its title and open state" <|
                \_ ->
                    cardIn Open
                        |> Query.find [ tag "details" ]
                        |> Event.simulate (Event.custom "toggle" (Encode.object [ ( "target", Encode.object [ ( "open", Encode.bool True ) ] ) ]))
                        |> Event.expect (ToggledMsg "Today" True)
            , test "each detail has an id from the card's id and its place in the card's details, one title or not" <|
                \_ ->
                    let
                        config : Piece.CardConfig Msg
                        config =
                            cardConfig NoPlace (\_ -> False) Open

                        card : Board.Card
                        card =
                            Fixtures.cardWithDetail
                    in
                    Piece.card { config | card = { card | details = card.details ++ card.details } }
                        |> Query.fromHtml
                        |> Query.findAll [ tag "details" ]
                        |> Expect.all
                            [ Query.index 0 >> Query.has [ id "detail-c1-0" ]
                            , Query.index 1 >> Query.has [ id "detail-c1-1" ]
                            ]
            ]
        , describe "option details box"
            [ test "is absent when no option's details are shown" <|
                \_ ->
                    optionBoxCard Nothing
                        |> Query.hasNot [ id "option-details-c1" ]
            , test "is the option-details piece with the card's id, outside the options" <|
                \_ ->
                    optionBoxCard (Just "9090")
                        |> Expect.all
                            [ Query.find [ id "option-details-c1" ]
                                >> Query.has [ attribute (Html.Attributes.attribute "data-piece" "option-details") ]
                            , Query.find [ class "options" ]
                                >> Query.hasNot [ id "option-details-c1" ]
                            ]
            , test "is titled with the option's text" <|
                \_ ->
                    optionBoxCard (Just "9090")
                        |> Query.find [ id "option-details-c1" ]
                        |> Query.find [ tag "h3" ]
                        |> Query.has [ exactText "9090" ]
            , test "is the element right after the options" <|
                \_ ->
                    optionBoxCard (Just "9090")
                        |> Query.children [ tag "div" ]
                        |> Query.first
                        |> Query.children []
                        |> Expect.all
                            [ Query.index 2 >> Query.has [ class "options" ]
                            , Query.index 3 >> Query.has [ id "option-details-c1" ]
                            ]
            , test "shows the title and body of each detail for that option and no other" <|
                \_ ->
                    optionBoxCard (Just "9090")
                        |> Query.find [ id "option-details-c1" ]
                        |> Expect.all
                            [ Query.has [ text "Why 9090", text "Nothing else listens there." ]
                            , Query.has [ text "Also 9090", text "A second note." ]
                            , Query.hasNot [ text "Why 8080" ]
                            , Query.hasNot [ text "The default." ]
                            , Query.hasNot [ text "Plain" ]
                            , Query.hasNot [ text "Not tied to an option." ]
                            ]
            , test "shows the other option's details when that option is shown" <|
                \_ ->
                    optionBoxCard (Just "8080")
                        |> Query.find [ id "option-details-c1" ]
                        |> Expect.all
                            [ Query.has [ text "Why 8080", text "The default." ]
                            , Query.hasNot [ text "Why 9090" ]
                            ]
            , test "every detail stays in the card's own detail list, closed" <|
                \_ ->
                    optionBoxCard (Just "9090")
                        |> Query.findAll [ tag "details" ]
                        |> Expect.all
                            [ Query.count (Expect.equal 4)
                            , Query.index 0 >> Query.has [ tag "summary", text "Why 9090" ]
                            , Query.index 3 >> Query.has [ tag "summary", text "Plain" ]
                            , Query.each (Query.hasNot [ attribute (Html.Attributes.attribute "open" "") ])
                            ]
            ]
        ]


sendSuite : Test
sendSuite =
    describe "Piece.send"
        [ test "with answers it is data-piece send, data-state with answers" <|
            \_ ->
                sendWith 3
                    |> Query.has
                        [ attribute (Html.Attributes.attribute "data-piece" "send")
                        , attribute (Html.Attributes.attribute "data-state" "with answers")
                        ]
        , test "with nothing answered it is data-state nothing answered" <|
            \_ ->
                sendWith 0
                    |> Query.has
                        [ attribute (Html.Attributes.attribute "data-piece" "send")
                        , attribute (Html.Attributes.attribute "data-state" "nothing answered")
                        ]
        , test "one answer reads Send 1 answer and is enabled" <|
            \_ ->
                sendWith 1
                    |> Query.find [ tag "button" ]
                    |> Expect.all
                        [ Query.has [ exactText "Send 1 answer" ]
                        , Query.hasNot [ attribute (Html.Attributes.disabled True) ]
                        ]
        , test "three answers read Send 3 answers" <|
            \_ ->
                sendWith 3
                    |> Query.find [ tag "button" ]
                    |> Query.has [ exactText "Send 3 answers" ]
        , test "none answered reads Send 0 answers and is disabled" <|
            \_ ->
                sendWith 0
                    |> Query.find [ tag "button" ]
                    |> Expect.all
                        [ Query.has [ exactText "Send 0 answers" ]
                        , Query.has [ attribute (Html.Attributes.disabled True) ]
                        ]
        , test "pressing the button sends onSend" <|
            \_ ->
                sendWith 2
                    |> Query.find [ tag "button" ]
                    |> Event.simulate Event.click
                    |> Event.expect SentMsg
        , test "not sending and not refused, it has no spinner and no refusal line" <|
            \_ ->
                sendWith 2
                    |> Expect.all
                        [ Query.findAll [ class "spinner" ] >> Query.count (Expect.equal 0)
                        , Query.findAll [ part "refused" ] >> Query.count (Expect.equal 0)
                        ]
        , describe "while sending it is disabled, with a spinner and the count it sends"
            (List.map
                (\{ name, answered, sending, label } ->
                    test name <|
                        \_ ->
                            Piece.send { answered = answered, sending = Just sending, refused = Nothing, onSend = SentMsg }
                                |> Query.fromHtml
                                |> Expect.all
                                    [ Query.has [ attribute (Html.Attributes.attribute "data-state" "sending") ]
                                    , Query.findAll [ class "spinner" ] >> Query.count (Expect.equal 1)
                                    , Query.find [ tag "button" ] >> Query.has [ exactText label ]
                                    , Query.find [ tag "button" ] >> Query.has [ attribute (Html.Attributes.disabled True) ]
                                    ]
                )
                [ { name = "one answer", answered = 1, sending = 1, label = "Sending 1 answer…" }
                , { name = "two answers", answered = 2, sending = 2, label = "Sending 2 answers…" }
                , { name = "two answers with a third picked since", answered = 3, sending = 2, label = "Sending 2 answers…" }
                ]
            )
        , test "a refusal is one line below the button, which stays enabled" <|
            \_ ->
                Piece.send { answered = 1, sending = Nothing, refused = Just "nothing to send", onSend = SentMsg }
                    |> Query.fromHtml
                    |> Query.children []
                    |> Expect.all
                        [ Query.index 0 >> Query.has [ tag "button", attribute (Html.Attributes.disabled False) ]
                        , Query.index 1 >> Query.has [ part "refused", exactText "Not sent: nothing to send" ]
                        ]
        ]


stackSuite : Test
stackSuite =
    describe "Piece.stack"
        [ test "an inactive stack is data-piece stack, data-state inactive" <|
            \_ ->
                stackIn Inactive "story-1" "Waiting on the port choice" 1
                    |> Query.has
                        [ attribute (Html.Attributes.attribute "data-piece" "stack")
                        , attribute (Html.Attributes.attribute "data-state" "inactive")
                        ]
        , test "an active stack is data-state active" <|
            \_ ->
                stackIn Active "story-1" "Waiting on the port choice" 1
                    |> Query.has [ attribute (Html.Attributes.attribute "data-state" "active") ]
        , test "the header shows the session name" <|
            \_ ->
                stackIn Inactive "story-1" "Waiting" 1
                    |> Query.find [ part "session" ]
                    |> Query.has [ exactText "session-a" ]
        , test "an inactive stack has no active label" <|
            \_ ->
                stackIn Inactive "story-1" "Waiting" 1
                    |> Query.hasNot [ part "active-label" ]
        , test "an active stack has the label active" <|
            \_ ->
                stackIn Active "story-1" "Waiting" 1
                    |> Query.find [ tag "h3" ]
                    |> Expect.all
                        [ Query.find [ part "active-label" ] >> Query.has [ exactText "active" ]
                        , Query.find [ part "session" ] >> Query.has [ exactText "session-a" ]
                        ]
        , test "a source shows its name and its briefing's first line in one element" <|
            \_ ->
                stackIn Inactive "story-1" "Waiting on the port choice" 1
                    |> Query.find [ part "source" ]
                    |> Expect.all
                        [ Query.find [ part "briefing" ] >> Query.has [ text "story-1", text "Waiting on the port choice" ]
                        , Query.findAll [ part "briefing" ] >> Query.count (Expect.equal 1)
                        ]
        , test "nothing says blocks" <|
            \_ ->
                stackIn Active "story-1" "Waiting" 1
                    |> Query.hasNot [ text "blocks" ]
        , test "the count's figure reads answered of total" <|
            \_ ->
                stackIn Inactive "story-1" "Waiting" 1
                    |> Query.find [ part "count" ]
                    |> Query.find [ part "figure" ]
                    |> Query.has [ exactText "1/3" ]
        , test "the count's figure is followed by its label, answered" <|
            \_ ->
                stackIn Inactive "story-1" "Waiting" 1
                    |> Query.find [ part "count" ]
                    |> Query.children []
                    |> Expect.all
                        [ Query.index 0 >> Query.has [ part "figure" ]
                        , Query.index 1 >> Query.has [ part "label", exactText "answered" ]
                        ]
        , test "the cards are drawn inside the stack" <|
            \_ ->
                stackIn Inactive "story-1" "Waiting" 1
                    |> Expect.all
                        [ Query.has [ text "card one" ]
                        , Query.has [ text "card two" ]
                        ]
        , test "each source holds its own cards and not the other source's" <|
            \_ ->
                stackOfTwoSources
                    |> Query.findAll [ part "source" ]
                    |> Expect.all
                        [ Query.count (Expect.equal 2)
                        , Query.index 0
                            >> Expect.all
                                [ Query.has [ text "story-2" ]
                                , Query.has [ text "card of two" ]
                                , Query.hasNot [ text "card of one" ]
                                ]
                        , Query.index 1
                            >> Expect.all
                                [ Query.has [ text "story-1" ]
                                , Query.has [ text "card of one" ]
                                , Query.hasNot [ text "card of two" ]
                                ]
                        ]
        , test "the send piece inside reflects the answered count" <|
            \_ ->
                stackIn Inactive "story-1" "Waiting" 1
                    |> Query.find [ attribute (Html.Attributes.attribute "data-piece" "send") ]
                    |> Expect.all
                        [ Query.has [ attribute (Html.Attributes.attribute "data-state" "with answers") ]
                        , Query.find [ tag "button" ] >> Query.has [ exactText "Send 1 answer" ]
                        ]
        , test "with nothing answered the send inside is disabled" <|
            \_ ->
                stackIn Inactive "story-1" "Waiting" 0
                    |> Query.find [ attribute (Html.Attributes.attribute "data-piece" "send") ]
                    |> Query.find [ tag "button" ]
                    |> Query.has [ attribute (Html.Attributes.disabled True) ]
        ]


stackWaitingSuite : Test
stackWaitingSuite =
    describe "Piece.stack of a waiting session"
        [ test "a stack of a session that is not waiting has no flag" <|
            \_ ->
                stackWaiting Nothing
                    |> Query.hasNot [ part "waiting" ]
        , test "a long message is folded: the reason and the first line as markdown, the other blocks behind it" <|
            \_ ->
                stackWaiting
                    (messageOf
                        [ RichText.Paragraph [ RichText.Text "I'll run ", RichText.Strong [ RichText.Text "the migration" ], RichText.Text " now." ]
                        , RichText.Paragraph [ RichText.Text "Then ", RichText.Emphasis [ RichText.Text "the tests" ], RichText.Text "." ]
                        ]
                    )
                    |> Query.find [ part "waiting" ]
                    |> Query.find [ tag "details" ]
                    |> Expect.all
                        [ Query.find [ tag "summary" ] >> Query.find [ part "waiting-for" ] >> Query.has [ exactText "waiting: permission prompt" ]
                        , Query.find [ tag "summary" ] >> Query.find [ part "first-line" ] >> Query.find [ tag "strong" ] >> Query.has [ exactText "the migration" ]
                        , Query.find [ tag "summary" ] >> Query.hasNot [ text "the tests" ]
                        , Query.find [ part "rest" ] >> Query.find [ part "rich-text" ] >> Query.find [ tag "em" ] >> Query.has [ exactText "the tests" ]
                        , Query.find [ part "rest" ] >> Query.hasNot [ text "the migration" ]
                        ]
        , describe "a message with no first line is behind the reason alone, whole"
            (List.map
                (\( name, doc, shown ) ->
                    test name <|
                        \_ ->
                            stackWaiting (messageOf doc)
                                |> Query.find [ part "waiting" ]
                                |> Query.find [ tag "details" ]
                                |> Expect.all
                                    [ Query.find [ tag "summary" ] >> Query.find [ part "waiting-for" ] >> Query.has [ exactText "waiting: permission prompt" ]
                                    , Query.find [ tag "summary" ] >> Query.hasNot [ part "first-line" ]
                                    , Query.find [ part "rest" ] >> Query.find [ part "rich-text" ] >> Query.has shown
                                    ]
                )
                [ ( "one that starts with a table"
                  , [ RichText.Table { align = [ RichText.AlignNone ], head = [ [ RichText.Text "Table" ] ], rows = [] } ]
                  , [ tag "table" ]
                  )
                , ( "one that starts with a rule", [ RichText.Rule, RichText.Paragraph [ RichText.Text "After." ] ], [ tag "hr" ] )
                , ( "one whose first line is blank", [ RichText.Paragraph [ RichText.Break, RichText.Text "After." ] ], [ text "After." ] )
                ]
            )
        , test "a message of one line is shown as it is, with nothing to open" <|
            \_ ->
                stackWaiting (messageOf [ RichText.Paragraph [ RichText.Text "I'll run the migration now." ] ])
                    |> Query.find [ part "waiting" ]
                    |> Expect.all
                        [ Query.find [ part "rich-text" ] >> Query.has [ text "I'll run the migration now." ]
                        , Query.hasNot [ tag "details" ]
                        , Query.hasNot [ part "first-line" ]
                        ]
        , test "bead ids in the first line and in the rest of a long message are links" <|
            \_ ->
                stackWaiting (messageOf [ RichText.Paragraph [ RichText.Text "Closing dk-7." ], RichText.Paragraph [ RichText.Text "Then dk-8." ] ])
                    |> Query.find [ part "waiting" ]
                    |> Expect.all
                        [ Query.find [ part "first-line" ] >> Query.has [ part "bead-link" ]
                        , Query.find [ part "rest" ] >> Query.has [ part "bead-link" ]
                        ]
        , test "a waiting session with no message has the flag and no text under it" <|
            \_ ->
                stackWaiting (Just { waitingFor = "input needed", message = "", messageDoc = [] })
                    |> Query.find [ part "waiting" ]
                    |> Expect.all
                        [ Query.find [ part "waiting-for" ] >> Query.has [ exactText "waiting: input needed" ]
                        , Query.hasNot [ part "rich-text" ]
                        , Query.hasNot [ tag "details" ]
                        ]
        , test "a bead id in the message is a link, as in a briefing" <|
            \_ ->
                stackWaiting (Just { waitingFor = "permission prompt", message = "Closing dk-7.", messageDoc = RichText.fromText "Closing dk-7." })
                    |> Query.find [ part "waiting" ]
                    |> Query.has [ part "bead-link" ]
        , test "an absolute path under the session's project is a file link in the message" <|
            \_ ->
                stackWaiting (messageOf (RichText.fromText "see /work/p/web/a.elm:3 now"))
                    |> Query.find [ part "waiting" ]
                    |> Query.find [ part "file-link" ]
                    |> Query.has [ tag "a", exactText "/work/p/web/a.elm:3" ]
        ]


messageOf : RichText.Doc -> Maybe Board.Waiting
messageOf doc =
    Just { waitingFor = "permission prompt", message = "as the doc reads", messageDoc = doc }


stackWaiting : Maybe Board.Waiting -> Query.Single Msg
stackWaiting waiting =
    Piece.stack
        { session = "session-a"
        , activity = Inactive
        , sources = []
        , answered = 0
        , total = 0
        , sending = Nothing
        , refused = Nothing
        , onSend = SentMsg
        , prefixes = [ "dk" ]
        , onBead = \_ -> BeadMsg
        , onBeadHover = \_ _ -> BeadMsg
        , onBeadLeave = BeadMsg
        , onToggleBriefing = \_ _ -> BeadMsg
        , waitingOpen = False
        , onToggleWaiting = \_ -> BeadMsg
        , project = "/work/p"
        , onFile = \_ _ -> BeadMsg
        , waiting = waiting
        }
        |> Query.fromHtml


{-| The count is worked out in Main from the session's cards, so these rows
draw the whole page from a board.
-}
stackCountSuite : Test
stackCountSuite =
    describe "a stack's count from its cards' statuses"
        [ test "a stack of three with one parked card reads \"0/3\" answered" <|
            \_ ->
                stackOfThreeWith Board.Later
                    |> Query.find [ part "count" ]
                    |> Fixtures.countReads "0/3"
        , test "a stack of three with one sent card reads \"0/2\" answered" <|
            \_ ->
                stackOfThreeWith Board.Sent
                    |> Expect.all
                        [ Query.find [ part "count" ] >> Fixtures.countReads "0/2"
                        , Query.hasNot [ id "card-c1" ]
                        ]
        ]


{-| The page's one stack: c1 in the given status, c2 and c3 open.
-}
stackOfThreeWith : Board.Status -> Query.Single Main.Msg
stackOfThreeWith status =
    let
        card : Board.Card
        card =
            Fixtures.card

        sessions : List Board.Session
        sessions =
            [ Fixtures.session [ { card | status = status }, { card | id = "c2" }, { card | id = "c3" } ] ]
    in
    Main.update (Main.BoardLoaded Nothing (Ok { emptyBoard | sessions = sessions })) Fixtures.fresh
        |> Tuple.first
        |> Main.view
        |> Query.fromHtml
        |> Query.find [ attribute (Html.Attributes.attribute "data-piece" "stack") ]


boardSuite : Test
boardSuite =
    describe "Piece.board"
        [ test "the board is data-piece board, data-state default" <|
            \_ ->
                boardIn
                    |> Query.has
                        [ attribute (Html.Attributes.attribute "data-piece" "board")
                        , attribute (Html.Attributes.attribute "data-state" "default")
                        ]
        , test "the project name is an h2" <|
            \_ ->
                boardIn
                    |> Query.find [ tag "h2" ]
                    |> Expect.all
                        [ Query.has [ exactText "docket" ]
                        , Query.has [ part "project" ]
                        ]
        , test "the stacks sit inside the board-stacks container" <|
            \_ ->
                boardIn
                    |> Query.find [ class "board-stacks" ]
                    |> Expect.all
                        [ Query.has [ text "stack one" ]
                        , Query.has [ text "stack two" ]
                        ]
        ]


lanesSuite : Test
lanesSuite =
    describe "Piece.lanes"
        [ test "the lanes are data-piece lanes, data-state default" <|
            \_ ->
                lanesIn
                    |> Query.has
                        [ attribute (Html.Attributes.attribute "data-piece" "lanes")
                        , attribute (Html.Attributes.attribute "data-state" "default")
                        ]
        , test "the lanes hold the boards given, in their order" <|
            \_ ->
                lanesIn
                    |> Query.children []
                    |> Expect.all
                        [ Query.count (Expect.equal 2)
                        , Query.index 0 >> Query.has [ text "lane one" ]
                        , Query.index 1 >> Query.has [ text "lane two" ]
                        ]
        ]


lanesIn : Query.Single Msg
lanesIn =
    Piece.lanes [ ( "one", Html.p [] [ Html.text "lane one" ] ), ( "two", Html.p [] [ Html.text "lane two" ] ) ]
        |> Query.fromHtml


mastheadSuite : Test
mastheadSuite =
    describe "Piece.masthead"
        [ test "it is data-piece masthead with no heading, which is the bar's" <|
            \_ ->
                mastheadIn (Just { stacks = 2, open = 2, answered = 2, parked = 1 })
                    |> Expect.all
                        [ Query.has [ attribute (Html.Attributes.attribute "data-piece" "masthead") ]
                        , Query.findAll [ tag "h1" ] >> Query.count (Expect.equal 0)
                        ]
        , describe "the summary reads"
            (List.map
                (\( counts, line ) ->
                    test line <|
                        \_ ->
                            mastheadIn (Just counts)
                                |> Query.find [ part "summary" ]
                                |> Query.has [ exactText line ]
                )
                [ ( { stacks = 0, open = 0, answered = 0, parked = 0 }, "0 stacks: 0 open, 0 answered, 0 parked" )
                , ( { stacks = 1, open = 1, answered = 0, parked = 0 }, "1 stack: 1 open, 0 answered, 0 parked" )
                , ( { stacks = 2, open = 4, answered = 5, parked = 6 }, "2 stacks: 4 open, 5 answered, 6 parked" )
                ]
            )
        , test "with no counts it shows no summary" <|
            \_ ->
                mastheadIn Nothing
                    |> Query.findAll [ part "summary" ]
                    |> Query.count (Expect.equal 0)
        ]


mastheadIn : Maybe { stacks : Int, open : Int, answered : Int, parked : Int } -> Query.Single Msg
mastheadIn counts =
    Piece.masthead counts
        |> Query.fromHtml


sendWith : Int -> Query.Single Msg
sendWith answered =
    Piece.send { answered = answered, sending = Nothing, refused = Nothing, onSend = SentMsg }
        |> Query.fromHtml


stackIn : Activity -> String -> String -> Int -> Query.Single Msg
stackIn activity name briefing answered =
    Piece.stack
        { session = "session-a"
        , activity = activity
        , sources =
            [ ( "one"
              , Just
                    { name = name
                    , title = Nothing
                    , briefing = RichText.fromText briefing
                    , open = False
                    , cards = [ ( "one", Html.p [] [ Html.text "card one" ] ), ( "two", Html.p [] [ Html.text "card two" ] ) ]
                    }
              )
            ]
        , answered = answered
        , total = 3
        , sending = Nothing
        , refused = Nothing
        , onSend = SentMsg
        , prefixes = []
        , onBead = \_ -> BeadMsg
        , onBeadHover = \_ _ -> BeadMsg
        , onBeadLeave = BeadMsg
        , onToggleBriefing = \_ _ -> BeadMsg
        , waitingOpen = False
        , onToggleWaiting = \_ -> BeadMsg
        , project = "/work/p"
        , onFile = \_ _ -> BeadMsg
        , waiting = Nothing
        }
        |> Query.fromHtml


stackOfTwoSources : Query.Single Msg
stackOfTwoSources =
    Piece.stack
        { session = "session-a"
        , activity = Inactive
        , sources =
            [ ( "two", Just { name = "story-2", title = Nothing, briefing = RichText.fromText "the README", open = False, cards = [ ( "two", Html.p [] [ Html.text "card of two" ] ) ] } )
            , ( "one", Just { name = "story-1", title = Nothing, briefing = RichText.fromText "the server", open = False, cards = [ ( "one", Html.p [] [ Html.text "card of one" ] ) ] } )
            ]
        , answered = 0
        , total = 2
        , sending = Nothing
        , refused = Nothing
        , onSend = SentMsg
        , prefixes = []
        , onBead = \_ -> BeadMsg
        , onBeadHover = \_ _ -> BeadMsg
        , onBeadLeave = BeadMsg
        , onToggleBriefing = \_ _ -> BeadMsg
        , waitingOpen = False
        , onToggleWaiting = \_ -> BeadMsg
        , project = "/work/p"
        , onFile = \_ _ -> BeadMsg
        , waiting = Nothing
        }
        |> Query.fromHtml


boardIn : Query.Single Msg
boardIn =
    Piece.board
        { project = "docket"
        , stacks = [ ( "one", Html.p [] [ Html.text "stack one" ] ), ( "two", Html.p [] [ Html.text "stack two" ] ) ]
        }
        |> Query.fromHtml


part : String -> Test.Html.Selector.Selector
part name =
    attribute (Html.Attributes.attribute "data-part" name)


keycapSuite : Test
keycapSuite =
    describe "keycaps"
        [ test "a keycap is a span of class k, data-piece keycap, data-state default and aria-hidden, holding its label" <|
            \_ ->
                Piece.keycap "S-s"
                    |> Query.fromHtml
                    |> Query.has
                        [ tag "span"
                        , class "k"
                        , attribute (Html.Attributes.attribute "data-piece" "keycap")
                        , attribute (Html.Attributes.attribute "data-state" "default")
                        , attribute (Html.Attributes.attribute "aria-hidden" "true")
                        , exactText "S-s"
                        ]
        , test "a card not in the Focused place shows no keycap" <|
            \_ ->
                cardPlaced NoPlace
                    |> Expect.all
                        [ Query.findAll [ keycapPiece ] >> Query.count (Expect.equal 0)
                        , Query.hasNot [ part "move-keys" ]
                        , Query.hasNot [ part "hint" ]
                        , Query.find [ tag "textarea" ] >> Query.has [ attribute (Html.Attributes.placeholder "Or type an answer") ]
                        ]
        , test "a typing card shows no letters, p, d, u or move keys, only the Enter and Esc hints after the Use button" <|
            \_ ->
                cardPlaced (Typing "")
                    |> Expect.all
                        [ Query.findAll [ keycapPiece ] >> Query.count (Expect.equal 2)
                        , Query.hasNot [ part "move-keys" ]
                        , Query.find [ class "options" ] >> Query.findAll [ keycapPiece ] >> Query.count (Expect.equal 0)
                        , Query.find [ class "actions" ] >> Query.children [] >> Query.index 0 >> Query.findAll [ keycapPiece ] >> Query.count (Expect.equal 0)
                        , Query.find [ class "actions" ] >> Query.findAll [ part "hint" ] >> Query.count (Expect.equal 2)
                        , Query.find [ class "actions" ] >> Query.children [] >> Query.index 2 >> Query.has [ tag "button", text "Use" ]
                        , Query.find [ class "actions" ] >> Query.children [] >> Query.index 3 >> Query.has [ part "hint", containing [ keycapLabelled "Enter" ], text "use" ]
                        , Query.find [ class "actions" ] >> Query.children [] >> Query.index 4 >> Query.has [ part "hint", containing [ keycapLabelled "Esc" ], text "leave" ]
                        , Query.find [ tag "textarea" ] >> Query.has [ attribute (Html.Attributes.placeholder "Or type an answer") ]
                        ]
        , test "a start here card shows no keycap and no move keys" <|
            \_ ->
                cardPlaced StartHere
                    |> Expect.all
                        [ Query.findAll [ keycapPiece ] >> Query.count (Expect.equal 0)
                        , Query.hasNot [ part "move-keys" ]
                        , Query.hasNot [ part "hint" ]
                        , Query.find [ class "options" ] >> Query.findAll [ keycapPiece ] >> Query.count (Expect.equal 0)
                        , Query.find [ tag "textarea" ] >> Query.has [ attribute (Html.Attributes.placeholder "Or type an answer") ]
                        ]
        , test "a focused card's option with its own details has a Shift keycap after its letter, before its text" <|
            \_ ->
                optionDetailsCardAt Focused
                    |> Query.find [ class "options" ]
                    |> Query.findAll [ tag "button" ]
                    |> Expect.all
                        [ Query.index 0 >> Query.children [] >> Expect.all [ Query.count (Expect.equal 3), Query.index 0 >> Query.has [ keycapLabelled "a" ], Query.index 1 >> Query.has [ keycapLabelled "S-a" ], Query.index 2 >> Query.has [ text "8080" ] ]
                        , Query.index 1 >> Query.children [] >> Expect.all [ Query.count (Expect.equal 2), Query.index 0 >> Query.has [ keycapLabelled "b" ], Query.index 1 >> Query.has [ text "9090" ] ]
                        ]
        , test "an option with no own details gets only its letter, though the card has other details" <|
            \_ ->
                optionDetailsCardAt Focused
                    |> Query.find [ class "options" ]
                    |> Query.findAll [ tag "button" ]
                    |> Query.index 1
                    |> Query.hasNot [ keycapLabelled "S-b" ]
        , test "the fourth option shows only d though it has details of its own, S-d being for all the details, and the third shows S-c" <|
            \_ ->
                optionDetailsOnDCardAt Focused
                    |> Query.find [ class "options" ]
                    |> Query.findAll [ tag "button" ]
                    |> Expect.all
                        [ Query.index 2 >> Query.findAll [ keycapPiece ] >> Query.count (Expect.equal 2)
                        , Query.index 2 >> Query.has [ keycapLabelled "c", keycapLabelled "S-c" ]
                        , Query.index 3 >> Query.findAll [ keycapPiece ] >> Query.count (Expect.equal 1)
                        , Query.index 3 >> Query.has [ keycapLabelled "d" ]
                        ]
        , test "the fifth option shows e and S-e when it has details of its own, only the fourth being left out" <|
            \_ ->
                optionDetailsOnECardAt Focused
                    |> Query.find [ class "options" ]
                    |> Query.findAll [ tag "button" ]
                    |> Expect.all
                        [ Query.index 4 >> Query.findAll [ keycapPiece ] >> Query.count (Expect.equal 2)
                        , Query.index 4 >> Query.has [ keycapLabelled "e", keycapLabelled "S-e" ]
                        ]
        , describe "an option's Shift keycap is only for the focused card"
            (List.map
                (\( name, place ) ->
                    test name <|
                        \_ ->
                            optionDetailsCardAt place
                                |> Query.find [ class "options" ]
                                |> Query.findAll [ keycapPiece ]
                                |> Query.count (Expect.equal 0)
                )
                [ ( "no place", NoPlace )
                , ( "typing", Typing "" )
                , ( "start here", StartHere )
                ]
            )
        , test "a focused open card starts each option button with its letter, then the option text" <|
            \_ ->
                cardPlaced Focused
                    |> Query.find [ class "options" ]
                    |> Query.findAll [ tag "button" ]
                    |> Expect.all
                        [ Query.count (Expect.equal 2)
                        , Query.index 0 >> Query.children [] >> Query.index 0 >> Query.has [ keycapLabelled "a" ]
                        , Query.index 0 >> Query.has [ text "8080 (suggested)" ]
                        , Query.index 1 >> Query.children [] >> Query.index 0 >> Query.has [ keycapLabelled "b" ]
                        , Query.index 1 >> Query.has [ text "9090" ]
                        ]
        , describe "a focused card shows the option letters in every answer state"
            (List.map
                (\( name, answer ) ->
                    test name <|
                        \_ ->
                            cardAt Focused (\_ -> False) answer
                                |> Query.find [ class "options" ]
                                |> Query.findAll [ tag "button" ]
                                |> Expect.all
                                    [ Query.index 0 >> Query.has [ containing [ keycapLabelled "a" ], text "8080" ]
                                    , Query.index 1 >> Query.has [ containing [ keycapLabelled "b" ], text "9090" ]
                                    ]
                )
                [ ( "open", Open )
                , ( "picked", Picked "9090" )
                , ( "typed", Typed "7070" )
                , ( "parked", Parked )
                ]
            )
        , test "a focused card's park button reads the keycap p, then park" <|
            \_ ->
                cardPlaced Focused
                    |> Query.find [ class "actions" ]
                    |> Query.findAll [ tag "button" ]
                    |> Query.index 0
                    |> Expect.all
                        [ Query.children [] >> Query.index 0 >> Query.has [ keycapLabelled "p" ]
                        , Query.has [ text "park" ]
                        ]
        , test "a focused card's answer field asks for the key t in its placeholder, with no keycap beside it" <|
            \_ ->
                cardPlaced Focused
                    |> Query.find [ tag "textarea" ]
                    |> Query.has [ attribute (Html.Attributes.placeholder "Or type an answer (t)") ]
        , test "a focused card's actions row ends with a details hint after the Use button, and has no go back hint" <|
            \_ ->
                cardAt Focused (\_ -> False) Open
                    |> Query.find [ class "actions" ]
                    |> Expect.all
                        [ Query.findAll [ part "hint" ] >> Query.count (Expect.equal 1)
                        , Query.findAll [ part "hint" ] >> Query.index 0 >> Query.has [ containing [ keycapLabelled "S-d" ], text "details" ]
                        , Query.children [] >> Query.index 2 >> Query.has [ tag "button", text "Use" ]
                        , Query.children [] >> Query.index 3 >> Query.has [ part "hint", text "details" ]
                        , Query.children [] >> Query.count (Expect.equal 4)
                        , Query.hasNot [ text "go back" ]
                        ]
        , test "a focused card with no details has no hint at all" <|
            \_ ->
                cardWithoutDetails Focused
                    |> Query.find [ class "actions" ]
                    |> Expect.all
                        [ Query.hasNot [ part "hint" ]
                        , Query.hasNot [ text "go back" ]
                        , Query.hasNot [ text "details" ]
                        ]
        , test "a focused card's position holds only the number, and the card has no move keys" <|
            \_ ->
                cardPlaced Focused
                    |> Expect.all
                        [ Query.find [ class "position" ] >> Query.has [ exactText "2" ]
                        , Query.hasNot [ part "move-keys" ]
                        , Query.find [ class "position" ] >> Query.hasNot [ keycapPiece ]
                        ]
        , test "the keycaps are all aria-hidden so the buttons keep their names" <|
            \_ ->
                cardPlaced Focused
                    |> Query.findAll [ keycapPiece ]
                    |> Expect.all
                        [ Query.count (Expect.equal 4)
                        , Query.each (Query.has [ attribute (Html.Attributes.attribute "aria-hidden" "true") ])
                        ]
        ]


keycapSuiteStacks : Test
keycapSuiteStacks =
    describe "stack keycaps"
        [ test "a stack of the card being typed in is active, labelled active, with no h l and no S-s" <|
            \_ ->
                stackIn ActiveTyping "story-1" "the briefing" 1
                    |> Expect.all
                        [ Query.has [ attribute (Html.Attributes.attribute "data-state" "active") ]
                        , Query.find [ part "active-label" ] >> Query.has [ exactText "active" ]
                        , Query.hasNot [ part "stack-keys" ]
                        , Query.findAll [ keycapPiece ] >> Query.count (Expect.equal 0)
                        , Query.find [ piece "send" ] >> Query.hasNot [ keycapPiece ]
                        , Query.find [ piece "send" ] >> Query.has [ text "Send 1 answer" ]
                        ]
        , test "an active stack's header holds the active label and no stack keys or keycaps" <|
            \_ ->
                stackIn Active "story-1" "the briefing" 1
                    |> Query.find [ class "shead" ]
                    |> Query.find [ tag "h3" ]
                    |> Expect.all
                        [ Query.children [] >> Query.index 1 >> Query.has [ part "active-label", exactText "active" ]
                        , Query.children [] >> Query.count (Expect.equal 2)
                        , Query.hasNot [ part "stack-keys" ]
                        , Query.findAll [ keycapPiece ] >> Query.count (Expect.equal 0)
                        ]
        , test "an active stack's Send button holds S-s after its label, and keeps its text" <|
            \_ ->
                stackIn Active "story-1" "the briefing" 1
                    |> Query.find [ piece "send" ]
                    |> Query.find [ tag "button" ]
                    |> Expect.all
                        [ Query.has [ text "Send 1 answer" ]
                        , Query.children [] >> Query.index 0 >> Query.has [ keycapLabelled "S-s" ]
                        ]
        , test "a stack starting here is inactive with no active label, and its header holds no stack keys" <|
            \_ ->
                stackIn StartingHere "story-1" "the briefing" 1
                    |> Expect.all
                        [ Query.has [ attribute (Html.Attributes.attribute "data-state" "inactive") ]
                        , Query.hasNot [ part "active-label" ]
                        , Query.find [ class "shead" ] >> Query.hasNot [ part "stack-keys" ]
                        , Query.find [ class "shead" ] >> Query.findAll [ keycapPiece ] >> Query.count (Expect.equal 0)
                        ]
        , test "a stack starting here has no keycap in its Send button, which keeps its text" <|
            \_ ->
                stackIn StartingHere "story-1" "the briefing" 1
                    |> Query.find [ piece "send" ]
                    |> Expect.all
                        [ Query.hasNot [ keycapPiece ]
                        , Query.find [ tag "button" ] >> Query.has [ exactText "Send 1 answer" ]
                        ]
        , test "an inactive stack shows no keycap in its header or its Send button" <|
            \_ ->
                stackIn Inactive "story-1" "the briefing" 1
                    |> Expect.all
                        [ Query.findAll [ keycapPiece ] >> Query.count (Expect.equal 0)
                        , Query.hasNot [ part "stack-keys" ]
                        , Query.find [ tag "button" ] >> Query.has [ exactText "Send 1 answer" ]
                        ]
        ]


piece : String -> Test.Html.Selector.Selector
piece name =
    attribute (Html.Attributes.attribute "data-piece" name)


keycapPiece : Test.Html.Selector.Selector
keycapPiece =
    piece "keycap"


keycapLabelled : String -> Test.Html.Selector.Selector
keycapLabelled label =
    Test.Html.Selector.all [ piece "keycap", exactText label ]


cardWithoutDetails : Place -> Query.Single Msg
cardWithoutDetails place =
    Piece.card
        { position = 2
        , card = Fixtures.card
        , answer = Open
        , place = place
        , details = \_ -> False
        , optionDetails = Nothing
        , onPick = PickedMsg
        , onPark = ParkedMsg
        , onType = TypedMsg
        , onUse = UsedMsg
        , onEnter = EnteredMsg
        , onToggle = ToggledMsg
        , onFocus = FocusedMsg
        , onChip = ChipMsg
        , onFieldFocus = FieldFocusedMsg
        , onFieldBlur = FieldBlurredMsg
        , onPress = Decode.fail "no press is heard"
        , earlier = { content = Piece.EarlierShort, onPress = ParkedMsg }
        , above = ""
        , shift = Nothing
        , optionKeys = [ "a", "b" ]
        , typed = ""
        , prefixes = []
        , onBead = \_ -> BeadMsg
        , onBeadHover = \_ _ -> BeadMsg
        , onBeadLeave = BeadMsg
        , project = "/work/p"
        , onFile = \_ _ -> BeadMsg
        }
        |> Query.fromHtml


optionDetailsCardAt : Place -> Query.Single Msg
optionDetailsCardAt place =
    let
        base : Board.Card
        base =
            Fixtures.card
    in
    Piece.card
        { position = 2
        , card =
            { base
                | details =
                    [ { emptyDetail | title = "Why 8080", body = "The default.", bodyDoc = RichText.fromText "The default.", option = Just "8080" }
                    , { emptyDetail | title = "Plain", body = "Not tied to an option.", bodyDoc = RichText.fromText "Not tied to an option.", option = Nothing }
                    ]
            }
        , answer = Open
        , place = place
        , details = \_ -> False
        , optionDetails = Nothing
        , onPick = PickedMsg
        , onPark = ParkedMsg
        , onType = TypedMsg
        , onUse = UsedMsg
        , onEnter = EnteredMsg
        , onToggle = ToggledMsg
        , onFocus = FocusedMsg
        , onChip = ChipMsg
        , onFieldFocus = FieldFocusedMsg
        , onFieldBlur = FieldBlurredMsg
        , onPress = Decode.fail "no press is heard"
        , earlier = { content = Piece.EarlierShort, onPress = ParkedMsg }
        , above = ""
        , shift = Nothing
        , optionKeys = [ "a", "b" ]
        , typed = ""
        , prefixes = []
        , onBead = \_ -> BeadMsg
        , onBeadHover = \_ _ -> BeadMsg
        , onBeadLeave = BeadMsg
        , project = "/work/p"
        , onFile = \_ _ -> BeadMsg
        }
        |> Query.fromHtml


optionDetailsOnDCardAt : Place -> Query.Single Msg
optionDetailsOnDCardAt place =
    let
        base : Board.Card
        base =
            Fixtures.card
    in
    Piece.card
        { position = 2
        , card =
            { base
                | options = [ "8080", "9090", "7070", "6060" ]
                , details =
                    [ { emptyDetail | title = "Why 7070", body = "Nothing else listens.", bodyDoc = RichText.fromText "Nothing else listens.", option = Just "7070" }
                    , { emptyDetail | title = "Why 6060", body = "A round number.", bodyDoc = RichText.fromText "A round number.", option = Just "6060" }
                    ]
            }
        , answer = Open
        , place = place
        , details = \_ -> False
        , optionDetails = Nothing
        , onPick = PickedMsg
        , onPark = ParkedMsg
        , onType = TypedMsg
        , onUse = UsedMsg
        , onEnter = EnteredMsg
        , onToggle = ToggledMsg
        , onFocus = FocusedMsg
        , onChip = ChipMsg
        , onFieldFocus = FieldFocusedMsg
        , onFieldBlur = FieldBlurredMsg
        , onPress = Decode.fail "no press is heard"
        , earlier = { content = Piece.EarlierShort, onPress = ParkedMsg }
        , above = ""
        , shift = Nothing
        , optionKeys = [ "a", "b", "c", "d" ]
        , typed = ""
        , prefixes = []
        , onBead = \_ -> BeadMsg
        , onBeadHover = \_ _ -> BeadMsg
        , onBeadLeave = BeadMsg
        , project = "/work/p"
        , onFile = \_ _ -> BeadMsg
        }
        |> Query.fromHtml


optionDetailsOnECardAt : Place -> Query.Single Msg
optionDetailsOnECardAt place =
    let
        base : Board.Card
        base =
            Fixtures.card
    in
    Piece.card
        { position = 2
        , card =
            { base
                | options = [ "8080", "9090", "7070", "6060", "5050" ]
                , details =
                    [ { emptyDetail | title = "Why 5050", body = "Nothing else listens.", bodyDoc = RichText.fromText "Nothing else listens.", option = Just "5050" }
                    ]
            }
        , answer = Open
        , place = place
        , details = \_ -> False
        , optionDetails = Nothing
        , onPick = PickedMsg
        , onPark = ParkedMsg
        , onType = TypedMsg
        , onUse = UsedMsg
        , onEnter = EnteredMsg
        , onToggle = ToggledMsg
        , onFocus = FocusedMsg
        , onChip = ChipMsg
        , onFieldFocus = FieldFocusedMsg
        , onFieldBlur = FieldBlurredMsg
        , onPress = Decode.fail "no press is heard"
        , earlier = { content = Piece.EarlierShort, onPress = ParkedMsg }
        , above = ""
        , shift = Nothing
        , optionKeys = [ "a", "b", "c", "d", "e" ]
        , typed = ""
        , prefixes = []
        , onBead = \_ -> BeadMsg
        , onBeadHover = \_ _ -> BeadMsg
        , onBeadLeave = BeadMsg
        , project = "/work/p"
        , onFile = \_ _ -> BeadMsg
        }
        |> Query.fromHtml


cardIn : Piece.Answer -> Query.Single Msg
cardIn =
    cardWith (\_ -> False)


cardWith : (String -> Bool) -> Piece.Answer -> Query.Single Msg
cardWith details answer =
    cardAt NoPlace details answer


cardPlaced : Place -> Query.Single Msg
cardPlaced place =
    cardAt place (\_ -> False) Open


cardAt : Place -> (String -> Bool) -> Piece.Answer -> Query.Single Msg
cardAt place details answer =
    Piece.card (cardConfig place details answer)
        |> Query.fromHtml


cardConfig : Place -> (String -> Bool) -> Piece.Answer -> Piece.CardConfig Msg
cardConfig place details answer =
    { position = 2
    , card = Fixtures.cardWithDetail
    , answer = answer
    , place = place
    , details = details
    , optionDetails = Nothing
    , onPick = PickedMsg
    , onPark = ParkedMsg
    , onType = TypedMsg
    , onUse = UsedMsg
    , onEnter = EnteredMsg
    , onToggle = ToggledMsg
    , onFocus = FocusedMsg
    , onChip = ChipMsg
    , onFieldFocus = FieldFocusedMsg
    , onFieldBlur = FieldBlurredMsg
    , onPress = Decode.fail "no press is heard"
    , earlier = { content = Piece.EarlierShort, onPress = ParkedMsg }
    , above = ""
    , shift = Nothing
    , optionKeys = [ "a", "b" ]
    , typed = ""
    , prefixes = []
    , onBead = \_ -> BeadMsg
    , onBeadHover = \_ _ -> BeadMsg
    , onBeadLeave = BeadMsg
    , project = "/work/p"
    , onFile = \_ _ -> BeadMsg
    }


optionBoxCard : Maybe String -> Query.Single Msg
optionBoxCard shown =
    Piece.card
        { position = 2
        , card =
            { cardWithOptionDetails
                | options = [ "8080", "9090" ]
            }
        , answer = Open
        , place = NoPlace
        , details = \_ -> False
        , optionDetails = shown
        , onPick = PickedMsg
        , onPark = ParkedMsg
        , onType = TypedMsg
        , onUse = UsedMsg
        , onEnter = EnteredMsg
        , onToggle = ToggledMsg
        , onFocus = FocusedMsg
        , onChip = ChipMsg
        , onFieldFocus = FieldFocusedMsg
        , onFieldBlur = FieldBlurredMsg
        , onPress = Decode.fail "no press is heard"
        , earlier = { content = Piece.EarlierShort, onPress = ParkedMsg }
        , above = ""
        , shift = Nothing
        , optionKeys = [ "a", "b" ]
        , typed = ""
        , prefixes = []
        , onBead = \_ -> BeadMsg
        , onBeadHover = \_ _ -> BeadMsg
        , onBeadLeave = BeadMsg
        , project = "/work/p"
        , onFile = \_ _ -> BeadMsg
        }
        |> Query.fromHtml


cardWithOptionDetails : Board.Card
cardWithOptionDetails =
    let
        card : Board.Card
        card =
            Fixtures.card
    in
    { card
        | details =
            [ { emptyDetail | title = "Why 9090", body = "Nothing else listens there.", bodyDoc = RichText.fromText "Nothing else listens there.", option = Just "9090" }
            , { emptyDetail | title = "Why 8080", body = "The default.", bodyDoc = RichText.fromText "The default.", option = Just "8080" }
            , { emptyDetail | title = "Also 9090", body = "A second note.", bodyDoc = RichText.fromText "A second note.", option = Just "9090" }
            , { emptyDetail | title = "Plain", body = "Not tied to an option.", bodyDoc = RichText.fromText "Not tied to an option.", option = Nothing }
            ]
    }


cardTyped : String -> Place -> Query.Single Msg
cardTyped typed place =
    Piece.card
        { position = 2
        , card = Fixtures.cardWithDetail
        , answer = Open
        , place = place
        , details = \_ -> False
        , optionDetails = Nothing
        , onPick = PickedMsg
        , onPark = ParkedMsg
        , onType = TypedMsg
        , onUse = UsedMsg
        , onEnter = EnteredMsg
        , onToggle = ToggledMsg
        , onFocus = FocusedMsg
        , onChip = ChipMsg
        , onFieldFocus = FieldFocusedMsg
        , onFieldBlur = FieldBlurredMsg
        , onPress = Decode.fail "no press is heard"
        , earlier = { content = Piece.EarlierShort, onPress = ParkedMsg }
        , above = ""
        , shift = Nothing
        , optionKeys = [ "a", "b" ]
        , typed = typed
        , prefixes = []
        , onBead = \_ -> BeadMsg
        , onBeadHover = \_ _ -> BeadMsg
        , onBeadLeave = BeadMsg
        , project = "/work/p"
        , onFile = \_ _ -> BeadMsg
        }
        |> Query.fromHtml


optionsRead : Query.Multiple Msg -> Expect.Expectation
optionsRead buttons =
    buttons
        |> Expect.all
            [ Query.count (Expect.equal 2)
            , Query.index 0 >> Query.has [ exactText "8080 (suggested)" ]
            , Query.index 1 >> Query.has [ exactText "9090" ]
            ]


actionsRead : Query.Single Msg -> Expect.Expectation
actionsRead card =
    card
        |> Query.find [ class "actions" ]
        |> Expect.all
            [ Query.findAll [ tag "button" ] >> Query.index 0 >> Query.has [ exactText "park" ]
            , Query.findAll [ tag "button" ] >> Query.index 1 >> Query.has [ exactText "Use" ]
            , Query.find [ tag "textarea" ] >> Query.has [ attribute (Html.Attributes.placeholder "Or type an answer") ]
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
                    |> Query.has [ boxState "empty" ]
        , test "with text the state is with text" <|
            \_ ->
                boxWith "The Send button is hidden"
                    |> Query.has [ boxState "with text" ]
        , test "the text area holds the text" <|
            \_ ->
                boxWith "The Send button is hidden"
                    |> Query.find [ id "report-text" ]
                    |> Expect.all
                        [ Query.has [ tag "textarea", part "text" ]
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
                        , part "files"
                        , attribute (Html.Attributes.type_ "file")
                        , attribute (Html.Attributes.multiple True)
                        ]
        , test "the chosen file names are listed" <|
            \_ ->
                Piece.reportBox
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
                    |> Query.find [ part "dropzone" ]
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
                    |> Query.find [ part "dropzone" ]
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
                    |> Query.find [ part "dropzone" ]
                    |> Event.simulate drop
                    |> Event.expect (FilesMsg [ { name = "shot.png", value = file } ])
        , test "the File button reads File and produces onSubmit" <|
            \_ ->
                boxWith ""
                    |> Query.find [ id "report-send" ]
                    |> Expect.all
                        [ Query.has [ tag "button", part "file", exactText "File" ]
                        , Event.simulate Event.click >> Event.expect SentMsg
                        ]
        , test "the Cancel button reads Cancel and produces onCancel" <|
            \_ ->
                boxWith ""
                    |> Query.find [ id "report-cancel" ]
                    |> Expect.all
                        [ Query.has [ tag "button", part "cancel", exactText "Cancel" ]
                        , Event.simulate Event.click >> Event.expect CancelledMsg
                        ]
        , test "what is unsent is drawn directly after Cancel" <|
            \_ ->
                Piece.reportBox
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


{-| The two text boxes, each drawn with what it is told of the Shift key, and the
message its Enter saves with.
-}
textBoxes : List { name : String, save : Msg, draw : Maybe (Piece.ShiftKey Msg) -> Query.Single Msg }
textBoxes =
    [ { name = "the answer field"
      , save = EnteredMsg
      , draw =
            \shift ->
                let
                    config : Piece.CardConfig Msg
                    config =
                        cardConfig NoPlace (\_ -> False) Open
                in
                Piece.card { config | shift = shift }
                    |> Query.fromHtml
                    |> Query.find [ tag "textarea" ]
      }
    , { name = "the report box"
      , save = SentMsg
      , draw = \shift -> reportBoxWith "" shift |> Query.find [ id "report-text" ]
      }
    ]


onAPhone : { pressed : Bool, held : Bool } -> Maybe (Piece.ShiftKey Msg)
onAPhone key =
    Just { pressed = key.pressed, held = key.held, onPress = ShiftPressedMsg, onRelease = ShiftReleasedMsg }


shiftSuite : Test
shiftSuite =
    describe "Shift in the text boxes"
        (List.map
            (\textBox ->
                describe textBox.name
                    [ describe "Enter on a phone saves unless Shift is held down with it, or was pressed since the text last changed"
                        (List.map
                            (\row ->
                                test row.name <|
                                    \_ ->
                                        textBox.draw (onAPhone { pressed = row.pressed, held = row.held })
                                            |> Event.simulate (keydown "Enter" row.shiftKey)
                                            |> row.expect textBox.save
                            )
                            [ { name = "no Shift saves", shiftKey = False, held = False, pressed = False, expect = savesWithNoNewLine }
                            , { name = "the phone's own Shift saves", shiftKey = True, held = False, pressed = False, expect = savesWithNoNewLine }
                            , { name = "Shift held down with Enter is left to the browser", shiftKey = True, held = True, pressed = False, expect = leftToTheBrowser }
                            , { name = "a held Shift the event does not report is left to the browser", shiftKey = False, held = True, pressed = False, expect = leftToTheBrowser }
                            , { name = "Shift tapped, then an Enter without it, is left to the browser", shiftKey = False, held = False, pressed = True, expect = leftToTheBrowser }
                            , { name = "Shift tapped, then an Enter with it, is left to the browser", shiftKey = True, held = False, pressed = True, expect = leftToTheBrowser }
                            ]
                        )
                    , test "on a phone, Shift going down sends onPress and stops, so Elm redraws before a fast Enter" <|
                        \_ ->
                            textBox.draw (onAPhone { pressed = False, held = False })
                                |> Event.simulate (keydown "Shift" True)
                                |> Expect.all [ Event.expect ShiftPressedMsg, Event.expectStopPropagation ]
                    , test "on a phone, Shift coming up sends onRelease and stops, so Elm redraws before a fast Enter" <|
                        \_ ->
                            textBox.draw (onAPhone { pressed = True, held = True })
                                |> Event.simulate (keyup "Shift" False)
                                |> Expect.all [ Event.expect ShiftReleasedMsg, Event.expectStopPropagation ]
                    , describe "what the box sends of the Shift key and of other keys"
                        (List.map
                            (\row ->
                                test row.name <|
                                    \_ ->
                                        textBox.draw row.shift
                                            |> Event.simulate row.event
                                            |> Event.toResult
                                            |> Result.toMaybe
                                            |> Expect.equal row.want
                            )
                            [ { name = "on a phone, the box losing focus with Shift held sends onRelease", shift = onAPhone { pressed = True, held = True }, event = focusout, want = Just ShiftReleasedMsg }
                            , { name = "on a phone, the box losing focus with Shift not held sends nothing", shift = onAPhone { pressed = True, held = False }, event = focusout, want = Nothing }
                            , { name = "on a phone, a letter going down sends nothing", shift = onAPhone { pressed = False, held = False }, event = keydown "a" False, want = Nothing }
                            , { name = "on a phone, a letter coming up sends nothing", shift = onAPhone { pressed = False, held = False }, event = keyup "a" False, want = Nothing }
                            , { name = "on a computer, Shift going down sends nothing", shift = Nothing, event = keydown "Shift" True, want = Nothing }
                            , { name = "on a computer, Shift coming up sends nothing", shift = Nothing, event = keyup "Shift" False, want = Nothing }
                            , { name = "on a computer, a letter coming up sends nothing", shift = Nothing, event = keyup "a" False, want = Nothing }
                            ]
                        )
                    ]
            )
            textBoxes
        )


savesWithNoNewLine : Msg -> Event.Event Msg -> Expect.Expectation
savesWithNoNewLine save =
    Expect.all [ Event.expect save, Event.expectPreventDefault ]


leftToTheBrowser : Msg -> Event.Event Msg -> Expect.Expectation
leftToTheBrowser _ =
    Event.toResult >> Result.toMaybe >> Expect.equal Nothing


keyup : String -> Bool -> ( String, Encode.Value )
keyup k shift =
    Event.custom "keyup"
        (Encode.object [ ( "key", Encode.string k ), ( "shiftKey", Encode.bool shift ) ])


focusout : ( String, Encode.Value )
focusout =
    Event.custom "focusout" (Encode.object [])


noticeSuite : Test
noticeSuite =
    describe "Piece.notice"
        [ test "it is report-notice, data-piece notice, data-state default, holding the text" <|
            \_ ->
                Piece.notice "Filed r1"
                    |> Query.fromHtml
                    |> Query.has
                        [ id "report-notice"
                        , attribute (Html.Attributes.attribute "data-piece" "notice")
                        , attribute (Html.Attributes.attribute "data-state" "default")
                        , exactText "Filed r1"
                        ]
        ]


reportButton : Query.Single Msg
reportButton =
    Piece.reportButton { onOpen = OpenedMsg }
        |> Query.fromHtml


boxWith : String -> Query.Single Msg
boxWith text_ =
    reportBoxWith text_ Nothing


reportBoxWith : String -> Maybe (Piece.ShiftKey Msg) -> Query.Single Msg
reportBoxWith text_ shift =
    Piece.reportBox
        { text = text_
        , files = []
        , unsent = Html.text ""
        , onType = TypedMsg
        , onFiles = FilesMsg
        , onDragOver = DraggedOverMsg
        , onSubmit = SentMsg
        , onCancel = CancelledMsg
        , shift = shift
        }
        |> Query.fromHtml


boxState : String -> Test.Html.Selector.Selector
boxState name =
    attribute (Html.Attributes.attribute "data-state" name)


type alias Mods =
    { shift : Bool, ctrl : Bool, alt : Bool, meta : Bool }


noMods : Mods
noMods =
    { shift = False, ctrl = False, alt = False, meta = False }


keydownWith : String -> Mods -> ( String, Encode.Value )
keydownWith k mods =
    Event.custom "keydown"
        (Encode.object
            [ ( "key", Encode.string k )
            , ( "shiftKey", Encode.bool mods.shift )
            , ( "ctrlKey", Encode.bool mods.ctrl )
            , ( "altKey", Encode.bool mods.alt )
            , ( "metaKey", Encode.bool mods.meta )
            ]
        )


keydown : String -> Bool -> ( String, Encode.Value )
keydown k shift =
    Event.custom "keydown"
        (Encode.object [ ( "key", Encode.string k ), ( "shiftKey", Encode.bool shift ) ])


keyListSuite : Test
keyListSuite =
    describe "Piece.keyList"
        [ test "it is the key-list piece in the default state" <|
            \_ ->
                keyList
                    |> Query.has
                        [ attribute (Html.Attributes.attribute "data-piece" "key-list")
                        , attribute (Html.Attributes.attribute "data-state" "default")
                        ]
        , test "it has two groups, On the page first and On a thread second, each headed by an h3" <|
            \_ ->
                keyList
                    |> Query.findAll [ part "group" ]
                    |> Expect.all
                        [ Query.count (Expect.equal 2)
                        , Query.index 0 >> Query.find [ tag "h3" ] >> Query.has [ exactText "On the page" ]
                        , Query.index 1 >> Query.find [ tag "h3" ] >> Query.has [ exactText "On a thread" ]
                        ]
        , test "the first group holds the page's rows and the second a card's, in the table's order" <|
            \_ ->
                keyList
                    |> Query.findAll [ part "group" ]
                    |> Expect.all
                        [ Query.index 0 >> Query.findAll [ part "row" ] >> Query.count (Expect.equal (List.length (rowsOf Keys.Page)))
                        , Query.index 1 >> Query.findAll [ part "row" ] >> Query.count (Expect.equal (List.length (rowsOf Keys.Card)))
                        , Query.index 0 >> Query.findAll [ part "row" ] >> Query.index 0 >> Query.has [ containing [ keycapLabelled "j" ], text "next thread" ]
                        , Query.index 0 >> Query.findAll [ part "row" ] >> Query.index 7 >> Query.has [ containing [ keycapLabelled "?" ], text "keys" ]
                        , Query.index 0 >> Query.findAll [ part "row" ] >> Query.index 8 >> Query.has [ containing [ keycapLabelled "Esc" ], text "close" ]
                        , Query.index 1 >> Query.findAll [ part "row" ] >> Query.index 0 >> Query.has [ text "pick an option" ]
                        , Query.index 1 >> Query.findAll [ part "row" ] >> Query.index 6 >> Query.has [ containing [ keycapLabelled "Esc" ], text "leave" ]
                        ]
        , test "it draws one row for every page and card row of Keys.table, so a row added to them shows with no other change" <|
            \_ ->
                keyList
                    |> Query.findAll [ part "row" ]
                    |> Query.count (Expect.equal (List.length threadRows))
        , describe "each page and card row of Keys.table, in order, holds the keycaps and the meaning the table gives"
            (List.indexedMap
                (\place row ->
                    test (scopeLabel row.scope ++ " row " ++ row.meaning) <|
                        \_ ->
                            keyList
                                |> Query.findAll [ part "row" ]
                                |> Query.index place
                                |> Expect.all
                                    [ Query.has [ text row.meaning ]
                                    , Query.findAll [ keycapPiece ] >> Query.count (Expect.equal (shownCount row))
                                    , Expect.all (List.indexedMap (\i label -> Query.findAll [ keycapPiece ] >> Query.index i >> Query.has [ exactText label ]) (shownKeys row))
                                    ]
                )
                threadRows
            )
        , test "the row of j reads j, then next thread" <|
            \_ ->
                rowAt 0
                    |> Expect.all
                        [ Query.findAll [ keycapPiece ] >> Query.count (Expect.equal 1)
                        , Query.has [ containing [ keycapLabelled "j" ], text "next thread" ]
                        ]
        , test "the pick row reads a to g pick an option, two keycaps with to between" <|
            \_ ->
                rowAt 9
                    |> Expect.all
                        [ Query.findAll [ keycapPiece ] >> Query.count (Expect.equal 2)
                        , Query.findAll [ keycapPiece ] >> Query.index 0 >> Query.has [ exactText "a" ]
                        , Query.findAll [ keycapPiece ] >> Query.index 1 >> Query.has [ exactText "g" ]
                        , Query.has [ text "to", text "pick an option" ]
                        , Query.hasNot [ containing [ keycapLabelled "d" ] ]
                        ]
        , test "the option details row has six keycaps, S-a to S-g without S-d, and reads that option's details" <|
            \_ ->
                rowAt 10
                    |> Expect.all
                        [ Query.findAll [ keycapPiece ] >> Query.count (Expect.equal 6)
                        , Query.findAll [ keycapPiece ] >> Query.index 0 >> Query.has [ exactText "S-a" ]
                        , Query.findAll [ keycapPiece ] >> Query.index 1 >> Query.has [ exactText "S-b" ]
                        , Query.findAll [ keycapPiece ] >> Query.index 2 >> Query.has [ exactText "S-c" ]
                        , Query.findAll [ keycapPiece ] >> Query.index 3 >> Query.has [ exactText "S-e" ]
                        , Query.findAll [ keycapPiece ] >> Query.index 4 >> Query.has [ exactText "S-f" ]
                        , Query.findAll [ keycapPiece ] >> Query.index 5 >> Query.has [ exactText "S-g" ]
                        , Query.has [ text ",", text "that option's details" ]
                        ]
        , test "its keycaps are the keycap piece, one per key shown across the whole list" <|
            \_ ->
                keyList
                    |> Query.findAll [ keycapPiece ]
                    |> Query.count (Expect.equal (List.sum (List.map shownCount threadRows)))
        , test "its Close button reads Close and sends onClose" <|
            \_ ->
                keyList
                    |> Query.find [ part "close" ]
                    |> Expect.all
                        [ Query.has [ tag "button", exactText "Close" ]
                        , Event.simulate Event.click >> Event.expect KeyListClosedMsg
                        ]
        ]


keysHintSuite : Test
keysHintSuite =
    describe "Piece.keysHint"
        [ test "it is a hint holding the keycap ? and the text keys" <|
            \_ ->
                Piece.keysHint
                    |> Query.fromHtml
                    |> Expect.all
                        [ Query.has [ part "keys-hint", class "hint" ]
                        , Query.has [ containing [ keycapLabelled "?" ] ]
                        , Query.has [ text "keys" ]
                        , Query.findAll [ keycapPiece ] >> Query.count (Expect.equal 1)
                        ]
        ]


keyList : Query.Single Msg
keyList =
    Piece.keyList { onClose = KeyListClosedMsg }
        |> Query.fromHtml


rowAt : Int -> Query.Single Msg
rowAt place =
    keyList
        |> Query.findAll [ part "row" ]
        |> Query.index place


{-| The rows the threads' key list draws: a bead's keys work on the backlog only.
-}
threadRows : List Keys.Row
threadRows =
    List.filter (\row -> row.scope /= Keys.Bead) Keys.table


rowsOf : Keys.Scope -> List Keys.Row
rowsOf scope =
    List.filter (\row -> row.scope == scope) Keys.table


shownKeys : Keys.Row -> List String
shownKeys row =
    case row.shown of
        Keys.Each ->
            row.keys

        Keys.Range ->
            List.take 1 row.keys ++ List.drop (List.length row.keys - 1) row.keys


shownCount : Keys.Row -> Int
shownCount row =
    List.length (shownKeys row)


scopeLabel : Keys.Scope -> String
scopeLabel scope =
    case scope of
        Keys.Page ->
            "page"

        Keys.Card ->
            "card"

        Keys.Bead ->
            "bead"
