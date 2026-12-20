module PieceTest exposing (suite)

import Board
import Expect
import File exposing (File)
import Fixtures
import Html
import Html.Attributes
import Json.Encode as Encode
import Piece exposing (Activity(..), Answer(..), Place(..))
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
    | ToggledMsg String Bool
    | SentMsg
    | OpenedMsg
    | FilesMsg (List File)
    | CancelledMsg
    | FocusedMsg
    | FieldFocusedMsg
    | FieldBlurredMsg


suite : Test
suite =
    describe "Piece"
        [ cardSuite
        , sendSuite
        , stackSuite
        , boardSuite
        , reportButtonSuite
        , reportBoxSuite
        , noticeSuite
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
        , test "an open card has no Answered label and no tag" <|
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
                    |> Query.find [ tag "input" ]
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
                    |> Query.find [ tag "input" ]
                    |> Event.simulate (Event.custom "focus" (Encode.object []))
                    |> Event.expect FieldFocusedMsg
        , test "blur on the answer field sends onFieldBlur" <|
            \_ ->
                cardIn Open
                    |> Query.find [ tag "input" ]
                    |> Event.simulate (Event.custom "blur" (Encode.object []))
                    |> Event.expect FieldBlurredMsg
        , test "the card's article carries the id card- and the card's id" <|
            \_ ->
                cardIn Open
                    |> Query.has [ tag "article", id "card-c1" ]
        , test "pressing Enter in the field sends onEnter" <|
            \_ ->
                cardIn Open
                    |> Query.find [ tag "input" ]
                    |> Event.simulate (Event.custom "keydown" (Encode.object [ ( "key", Encode.string "Enter" ) ]))
                    |> Event.expect EnteredMsg
        , test "the field shows the typed text when the place is not typing" <|
            \_ ->
                cardTyped "retry twice" NoPlace
                    |> Query.find [ tag "input" ]
                    |> Query.has [ attribute (Html.Attributes.value "retry twice") ]
        , test "the text of the place typing wins over the typed text" <|
            \_ ->
                cardTyped "retry twice" (Typing "retry")
                    |> Query.find [ tag "input" ]
                    |> Query.has [ attribute (Html.Attributes.value "retry") ]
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
            , test "the options, field and buttons stay" <|
                \_ ->
                    cardIn Parked
                        |> Expect.all
                            [ Query.find [ class "options" ] >> Query.findAll [ tag "button" ] >> optionsRead
                            , actionsRead
                            ]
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
            , test "a typing card holds the typed text in its field" <|
                \_ ->
                    cardPlaced (Typing "Retry twice, then flag")
                        |> Query.find [ tag "input" ]
                        |> Query.has [ attribute (Html.Attributes.value "Retry twice, then flag") ]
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
                            [ Query.index 3 >> Query.has [ class "options" ]
                            , Query.index 4 >> Query.has [ id "option-details-c1" ]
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
        , test "a source shows its name and Briefing: before the first line" <|
            \_ ->
                stackIn Inactive "story-1" "Waiting on the port choice" 1
                    |> Query.find [ part "source" ]
                    |> Expect.all
                        [ Query.has [ text "story-1" ]
                        , Query.has [ text "Briefing: Waiting on the port choice" ]
                        ]
        , test "only the first briefing line is prefixed, each line is its own element" <|
            \_ ->
                stackIn Inactive "story-1" "First line\nSecond line" 1
                    |> Query.find [ part "source" ]
                    |> Expect.all
                        [ Query.has [ text "Briefing: First line" ]
                        , Query.has [ text "Second line" ]
                        , Query.hasNot [ text "Briefing: Second line" ]
                        , Query.findAll [ tag "div" ] >> Query.count (Expect.equal 2)
                        , Query.findAll [ tag "div" ] >> Query.index 0 >> Query.has [ exactText "Briefing: First line" ]
                        , Query.findAll [ tag "div" ] >> Query.index 1 >> Query.has [ exactText "Second line" ]
                        ]
        , test "nothing says blocks" <|
            \_ ->
                stackIn Active "story-1" "Waiting" 1
                    |> Query.hasNot [ text "blocks" ]
        , test "the count reads answered of total" <|
            \_ ->
                stackIn Inactive "story-1" "Waiting" 1
                    |> Query.find [ part "count" ]
                    |> Query.has [ exactText "1/3 answered" ]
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


sendWith : Int -> Query.Single Msg
sendWith answered =
    Piece.send { answered = answered, onSend = SentMsg }
        |> Query.fromHtml


stackIn : Activity -> String -> String -> Int -> Query.Single Msg
stackIn activity name briefing answered =
    Piece.stack
        { session = "session-a"
        , activity = activity
        , sources =
            [ { name = name
              , briefing = briefing
              , cards = [ Html.p [] [ Html.text "card one" ], Html.p [] [ Html.text "card two" ] ]
              }
            ]
        , answered = answered
        , total = 3
        , onSend = SentMsg
        }
        |> Query.fromHtml


stackOfTwoSources : Query.Single Msg
stackOfTwoSources =
    Piece.stack
        { session = "session-a"
        , activity = Inactive
        , sources =
            [ { name = "story-2", briefing = "the README", cards = [ Html.p [] [ Html.text "card of two" ] ] }
            , { name = "story-1", briefing = "the server", cards = [ Html.p [] [ Html.text "card of one" ] ] }
            ]
        , answered = 0
        , total = 2
        , onSend = SentMsg
        }
        |> Query.fromHtml


boardIn : Query.Single Msg
boardIn =
    Piece.board
        { project = "docket"
        , stacks = [ Html.p [] [ Html.text "stack one" ], Html.p [] [ Html.text "stack two" ] ]
        }
        |> Query.fromHtml


part : String -> Test.Html.Selector.Selector
part name =
    attribute (Html.Attributes.attribute "data-part" name)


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
    Piece.card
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
        , onFieldFocus = FieldFocusedMsg
        , onFieldBlur = FieldBlurredMsg
        , typed = ""
        }
        |> Query.fromHtml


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
        , onFieldFocus = FieldFocusedMsg
        , onFieldBlur = FieldBlurredMsg
        , typed = ""
        }
        |> Query.fromHtml


cardWithOptionDetails : Board.Card
cardWithOptionDetails =
    let
        card =
            Fixtures.card
    in
    { card
        | details =
            [ { title = "Why 9090", body = "Nothing else listens there.", option = Just "9090" }
            , { title = "Why 8080", body = "The default.", option = Just "8080" }
            , { title = "Also 9090", body = "A second note.", option = Just "9090" }
            , { title = "Plain", body = "Not tied to an option.", option = Nothing }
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
        , onFieldFocus = FieldFocusedMsg
        , onFieldBlur = FieldBlurredMsg
        , typed = typed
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
            , Query.find [ tag "input" ] >> Query.has [ attribute (Html.Attributes.placeholder "Or type an answer") ]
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
        ]


reportBoxSuite : Test
reportBoxSuite =
    describe "Piece.reportBox"
        [ test "it is the report-box div, data-piece report-box" <|
            \_ ->
                boxWith "" Nothing
                    |> Query.has
                        [ tag "div"
                        , id "report-box"
                        , attribute (Html.Attributes.attribute "data-piece" "report-box")
                        ]
        , test "with no text and no error the state is empty" <|
            \_ ->
                boxWith "" Nothing
                    |> Query.has [ boxState "empty" ]
        , test "with text the state is with text" <|
            \_ ->
                boxWith "The Send button is hidden" Nothing
                    |> Query.has [ boxState "with text" ]
        , test "with an error the state is with error" <|
            \_ ->
                boxWith "" (Just "Cannot reach the server")
                    |> Query.has [ boxState "with error" ]
        , test "an error wins over text" <|
            \_ ->
                boxWith "The Send button is hidden" (Just "Cannot reach the server")
                    |> Query.has [ boxState "with error" ]
        , test "the text area holds the text" <|
            \_ ->
                boxWith "The Send button is hidden" Nothing
                    |> Query.find [ id "report-text" ]
                    |> Expect.all
                        [ Query.has [ tag "textarea", part "text" ]
                        , Query.has [ attribute (Html.Attributes.value "The Send button is hidden") ]
                        ]
        , test "typing in the text area produces onType with the text" <|
            \_ ->
                boxWith "" Nothing
                    |> Query.find [ id "report-text" ]
                    |> Event.simulate (Event.input "too small")
                    |> Event.expect (TypedMsg "too small")
        , test "Enter in the text area produces onSubmit" <|
            \_ ->
                boxWith "" Nothing
                    |> Query.find [ id "report-text" ]
                    |> Event.simulate (keydown "Enter" False)
                    |> Event.expect SentMsg
        , test "Shift+Enter in the text area produces nothing" <|
            \_ ->
                boxWith "" Nothing
                    |> Query.find [ id "report-text" ]
                    |> Event.simulate (keydown "Enter" True)
                    |> Event.toResult
                    |> Result.toMaybe
                    |> Expect.equal Nothing
        , test "another key in the text area produces nothing" <|
            \_ ->
                boxWith "" Nothing
                    |> Query.find [ id "report-text" ]
                    |> Event.simulate (keydown "a" False)
                    |> Event.toResult
                    |> Result.toMaybe
                    |> Expect.equal Nothing
        , test "the file input is a multiple file input" <|
            \_ ->
                boxWith "" Nothing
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
                    , error = Nothing
                    , onType = TypedMsg
                    , onFiles = FilesMsg
                    , onSubmit = SentMsg
                    , onCancel = CancelledMsg
                    }
                    |> Query.fromHtml
                    |> Expect.all
                        [ Query.has [ text "shot.png" ]
                        , Query.has [ text "log.txt" ]
                        ]
        , test "the File button reads File and produces onSubmit" <|
            \_ ->
                boxWith "" Nothing
                    |> Query.find [ id "report-send" ]
                    |> Expect.all
                        [ Query.has [ tag "button", part "file", exactText "File" ]
                        , Event.simulate Event.click >> Event.expect SentMsg
                        ]
        , test "the Cancel button reads Cancel and produces onCancel" <|
            \_ ->
                boxWith "" Nothing
                    |> Query.find [ id "report-cancel" ]
                    |> Expect.all
                        [ Query.has [ tag "button", part "cancel", exactText "Cancel" ]
                        , Event.simulate Event.click >> Event.expect CancelledMsg
                        ]
        , test "without an error there is no error element" <|
            \_ ->
                boxWith "The Send button is hidden" Nothing
                    |> Query.hasNot [ id "report-error" ]
        , test "with an error the error element holds the error text" <|
            \_ ->
                boxWith "" (Just "Cannot reach the server")
                    |> Query.find [ id "report-error" ]
                    |> Query.has [ tag "div", part "error", exactText "Cannot reach the server" ]
        ]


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


boxWith : String -> Maybe String -> Query.Single Msg
boxWith text_ error =
    Piece.reportBox
        { text = text_
        , files = []
        , error = error
        , onType = TypedMsg
        , onFiles = FilesMsg
        , onSubmit = SentMsg
        , onCancel = CancelledMsg
        }
        |> Query.fromHtml


boxState : String -> Test.Html.Selector.Selector
boxState name =
    attribute (Html.Attributes.attribute "data-state" name)


keydown : String -> Bool -> ( String, Encode.Value )
keydown k shift =
    Event.custom "keydown"
        (Encode.object [ ( "key", Encode.string k ), ( "shiftKey", Encode.bool shift ) ])
