module PieceTest exposing (suite)

import Board
import Expect
import Fixtures
import Html.Attributes
import Json.Encode as Encode
import Piece exposing (Answer(..), Place(..))
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, class, containing, exactText, tag, text)


type Msg
    = PickedMsg String
    | ParkedMsg
    | TypedMsg String
    | UsedMsg
    | ToggledMsg String Bool


suite : Test
suite =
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
        ]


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
        , onPick = PickedMsg
        , onPark = ParkedMsg
        , onType = TypedMsg
        , onUse = UsedMsg
        , onToggle = ToggledMsg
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
