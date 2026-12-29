module Threads.CardViewTest exposing (suite)

import Expect
import Fixtures exposing (emptyDetail)
import Html.Attributes
import Json.Encode as Encode
import Kit.Controls as Controls
import Kit.RichText as RichText
import State.Snapshot as Snapshot
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, class, containing, exactText, id, tag, text)
import TestQuery exposing (dataPart, openAttribute)
import Threads.CardView as CardView exposing (Answer(..), Place(..))
import ViewFixtures exposing (keycapLabelled, keycapPiece, keydown, keydownWith, noMods)


type Msg
    = PickedMsg String
    | ParkedMsg
    | TypedMsg String
    | UsedMsg
    | EnteredMsg
    | ToggledMsg String Bool
    | FocusedMsg
    | TypedAnswerMsg
    | FieldFocusedMsg
    | FieldBlurredMsg
    | ButtonDownMsg
    | OtherMsg


suite : Test
suite =
    describe "CardView"
        [ cardSuite
        , keycapSuite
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
                        , Query.hasNot [ dataPart "tag" ]
                        ]
        , test "the position is shown before the question" <|
            \_ ->
                cardIn Open
                    |> Query.has [ text "2", text "Which port?" ]
        , test "the question, the recommendation and the why are shown" <|
            \_ ->
                cardIn Open
                    |> Expect.all
                        [ Query.find [ dataPart "question" ] >> Query.has [ text "Which port?" ]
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
        , describe "a mousedown keeps the cursor where it is and goes on to the card"
            (List.concatMap
                (\( state, answer ) ->
                    List.map
                        (\label ->
                            test (label ++ " of a card " ++ state) <|
                                \_ ->
                                    cardAt Focused (\_ -> False) answer
                                        |> Query.find [ tag "button", containing [ text label ] ]
                                        |> Event.simulate (Event.custom "mousedown" (Encode.object [ ( "button", Encode.int 0 ) ]))
                                        |> Expect.all
                                            [ Event.expect ButtonDownMsg
                                            , Event.expectPreventDefault
                                            , Event.expectNotStopPropagation
                                            ]
                        )
                        [ "8080", "9090", "park", "Use" ]
                )
                [ ( "open", Open ), ( "answered by an option", Picked "9090" ), ( "parked", Parked ) ]
            )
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
            , test "the typed answer reads Typed, then the answer, then a tick" <|
                \_ ->
                    cardIn (Typed "7070")
                        |> Query.find [ class "typed-answer" ]
                        |> Expect.all
                            [ Query.has [ text "Typed" ]
                            , Query.has [ text "7070 ✓" ]
                            ]
            , test "a click on the typed answer sends onTypedAnswer and goes on to the card" <|
                \_ ->
                    cardIn (Typed "7070")
                        |> Query.find [ class "typed-answer" ]
                        |> Event.simulate Event.click
                        |> Expect.all
                            [ Event.expect TypedAnswerMsg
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
                        |> Query.find [ dataPart "tag" ]
                        |> Query.has [ text "parked" ]
            , test "the question is struck through" <|
                \_ ->
                    cardIn Parked
                        |> Query.find [ dataPart "question" ]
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
                            , Query.hasNot [ dataPart "tag" ]
                            ]
            , test "a typing card is data-place typing, tagged Typing and not Start here" <|
                \_ ->
                    cardPlaced (Typing "Retry twice, then flag")
                        |> Expect.all
                            [ Query.has
                                [ attribute (Html.Attributes.attribute "data-state" "open")
                                , attribute (Html.Attributes.attribute "data-place" "typing")
                                ]
                            , Query.find [ dataPart "tag" ] >> Query.has [ exactText "Typing" ]
                            , Query.findAll [ dataPart "tag" ] >> Query.count (Expect.equal 1)
                            ]
            , test "a start here card is data-place start here and tagged Start here" <|
                \_ ->
                    cardPlaced StartHere
                        |> Expect.all
                            [ Query.has
                                [ attribute (Html.Attributes.attribute "data-state" "open")
                                , attribute (Html.Attributes.attribute "data-place" "start here")
                                ]
                            , Query.find [ dataPart "tag" ] >> Query.has [ exactText "Start here" ]
                            , Query.findAll [ dataPart "tag" ] >> Query.count (Expect.equal 1)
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
                        |> Query.hasNot [ openAttribute ]
            , test "a detail the details function says is open has the open attribute" <|
                \_ ->
                    cardWith (\_ -> True) Open
                        |> Query.find [ tag "details" ]
                        |> Query.has [ openAttribute ]
            , test "toggling a detail sends onToggle with its title and open state" <|
                \_ ->
                    cardIn Open
                        |> Query.find [ tag "details" ]
                        |> Event.simulate (Event.custom "toggle" (Encode.object [ ( "target", Encode.object [ ( "open", Encode.bool True ) ] ) ]))
                        |> Event.expect (ToggledMsg "Today" True)
            , test "each detail has an id from the card's id and its place in the card's details, one title or not" <|
                \_ ->
                    let
                        config : CardView.CardConfig Msg
                        config =
                            cardConfig NoPlace (\_ -> False) Open

                        card : Snapshot.Card
                        card =
                            Fixtures.cardWithDetail
                    in
                    CardView.card { config | card = { card | details = card.details ++ card.details } }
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
                            , Query.each (Query.hasNot [ openAttribute ])
                            ]
            ]
        ]


keycapSuite : Test
keycapSuite =
    describe "keycaps"
        [ test "a keycap is a span of class k, data-piece keycap, data-state default and aria-hidden, holding its label" <|
            \_ ->
                Controls.keycap "S-s"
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
                        , Query.hasNot [ dataPart "move-keys" ]
                        , Query.hasNot [ dataPart "hint" ]
                        , Query.find [ tag "textarea" ] >> Query.has [ attribute (Html.Attributes.placeholder "Or type an answer") ]
                        ]
        , test "a typing card shows no letters, p, d, u or move keys, only the Enter and Esc hints after the Use button" <|
            \_ ->
                cardPlaced (Typing "")
                    |> Expect.all
                        [ Query.findAll [ keycapPiece ] >> Query.count (Expect.equal 2)
                        , Query.hasNot [ dataPart "move-keys" ]
                        , Query.find [ class "options" ] >> Query.findAll [ keycapPiece ] >> Query.count (Expect.equal 0)
                        , Query.find [ class "actions" ] >> Query.children [] >> Query.index 0 >> Query.findAll [ keycapPiece ] >> Query.count (Expect.equal 0)
                        , Query.find [ class "actions" ] >> Query.findAll [ dataPart "hint" ] >> Query.count (Expect.equal 2)
                        , Query.find [ class "actions" ] >> Query.children [] >> Query.index 2 >> Query.has [ tag "button", text "Use" ]
                        , Query.find [ class "actions" ] >> Query.children [] >> Query.index 3 >> Query.has [ dataPart "hint", containing [ keycapLabelled "Enter" ], text "use" ]
                        , Query.find [ class "actions" ] >> Query.children [] >> Query.index 4 >> Query.has [ dataPart "hint", containing [ keycapLabelled "Esc" ], text "leave" ]
                        , Query.find [ tag "textarea" ] >> Query.has [ attribute (Html.Attributes.placeholder "Or type an answer") ]
                        ]
        , test "a start here card shows no keycap and no move keys" <|
            \_ ->
                cardPlaced StartHere
                    |> Expect.all
                        [ Query.findAll [ keycapPiece ] >> Query.count (Expect.equal 0)
                        , Query.hasNot [ dataPart "move-keys" ]
                        , Query.hasNot [ dataPart "hint" ]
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
                        [ Query.findAll [ dataPart "hint" ] >> Query.count (Expect.equal 1)
                        , Query.findAll [ dataPart "hint" ] >> Query.index 0 >> Query.has [ containing [ keycapLabelled "S-d" ], text "details" ]
                        , Query.children [] >> Query.index 2 >> Query.has [ tag "button", text "Use" ]
                        , Query.children [] >> Query.index 3 >> Query.has [ dataPart "hint", text "details" ]
                        , Query.children [] >> Query.count (Expect.equal 4)
                        , Query.hasNot [ text "go back" ]
                        ]
        , test "a focused card with no details has no hint at all" <|
            \_ ->
                cardWithoutDetails Focused
                    |> Query.find [ class "actions" ]
                    |> Expect.all
                        [ Query.hasNot [ dataPart "hint" ]
                        , Query.hasNot [ text "go back" ]
                        , Query.hasNot [ text "details" ]
                        ]
        , test "a focused card's position holds only the number, and the card has no move keys" <|
            \_ ->
                cardPlaced Focused
                    |> Expect.all
                        [ Query.find [ class "position" ] >> Query.has [ exactText "2" ]
                        , Query.hasNot [ dataPart "move-keys" ]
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


cardWithoutDetails : Place -> Query.Single Msg
cardWithoutDetails place =
    let
        base : CardView.CardConfig Msg
        base =
            ViewFixtures.cardConfig OtherMsg
    in
    CardView.card
        { base
            | position = 2
            , card = Fixtures.card
            , place = place
        }
        |> Query.fromHtml


optionDetailsCardAt : Place -> Query.Single Msg
optionDetailsCardAt place =
    let
        base : Snapshot.Card
        base =
            Fixtures.card

        config : CardView.CardConfig Msg
        config =
            ViewFixtures.cardConfig OtherMsg
    in
    CardView.card
        { config
            | position = 2
            , card =
                { base
                    | details =
                        [ { emptyDetail | title = "Why 8080", body = "The default.", bodyDoc = RichText.fromText "The default.", option = Just "8080" }
                        , { emptyDetail | title = "Plain", body = "Not tied to an option.", bodyDoc = RichText.fromText "Not tied to an option.", option = Nothing }
                        ]
                }
            , place = place
            , optionKeys = [ "a", "b" ]
        }
        |> Query.fromHtml


optionDetailsOnDCardAt : Place -> Query.Single Msg
optionDetailsOnDCardAt place =
    let
        base : Snapshot.Card
        base =
            Fixtures.card

        config : CardView.CardConfig Msg
        config =
            ViewFixtures.cardConfig OtherMsg
    in
    CardView.card
        { config
            | position = 2
            , card =
                { base
                    | options = [ "8080", "9090", "7070", "6060" ]
                    , details =
                        [ { emptyDetail | title = "Why 7070", body = "Nothing else listens.", bodyDoc = RichText.fromText "Nothing else listens.", option = Just "7070" }
                        , { emptyDetail | title = "Why 6060", body = "A round number.", bodyDoc = RichText.fromText "A round number.", option = Just "6060" }
                        ]
                }
            , place = place
            , optionKeys = [ "a", "b", "c", "d" ]
        }
        |> Query.fromHtml


optionDetailsOnECardAt : Place -> Query.Single Msg
optionDetailsOnECardAt place =
    let
        base : Snapshot.Card
        base =
            Fixtures.card

        config : CardView.CardConfig Msg
        config =
            ViewFixtures.cardConfig OtherMsg
    in
    CardView.card
        { config
            | position = 2
            , card =
                { base
                    | options = [ "8080", "9090", "7070", "6060", "5050" ]
                    , details =
                        [ { emptyDetail | title = "Why 5050", body = "Nothing else listens.", bodyDoc = RichText.fromText "Nothing else listens.", option = Just "5050" }
                        ]
                }
            , place = place
            , optionKeys = [ "a", "b", "c", "d", "e" ]
        }
        |> Query.fromHtml


cardIn : CardView.Answer -> Query.Single Msg
cardIn =
    cardWith (\_ -> False)


cardWith : (String -> Bool) -> CardView.Answer -> Query.Single Msg
cardWith details answer =
    cardAt NoPlace details answer


cardPlaced : Place -> Query.Single Msg
cardPlaced place =
    cardAt place (\_ -> False) Open


cardAt : Place -> (String -> Bool) -> CardView.Answer -> Query.Single Msg
cardAt place details answer =
    CardView.card (cardConfig place details answer)
        |> Query.fromHtml


cardConfig : Place -> (String -> Bool) -> CardView.Answer -> CardView.CardConfig Msg
cardConfig place details answer =
    let
        base : CardView.CardConfig Msg
        base =
            ViewFixtures.cardConfig OtherMsg
    in
    { base
        | position = 2
        , card = Fixtures.cardWithDetail
        , answer = answer
        , place = place
        , details = details
        , onPick = PickedMsg
        , onPark = ParkedMsg
        , onType = TypedMsg
        , onUse = UsedMsg
        , onEnter = EnteredMsg
        , onButtonDown = ButtonDownMsg
        , onToggle = ToggledMsg
        , onFocus = FocusedMsg
        , onTypedAnswer = TypedAnswerMsg
        , onFieldFocus = FieldFocusedMsg
        , onFieldBlur = FieldBlurredMsg
        , shift = Nothing
        , optionKeys = [ "a", "b" ]
    }


optionBoxCard : Maybe String -> Query.Single Msg
optionBoxCard shown =
    let
        base : CardView.CardConfig Msg
        base =
            ViewFixtures.cardConfig OtherMsg
    in
    CardView.card
        { base
            | position = 2
            , card = { cardWithOptionDetails | options = [ "8080", "9090" ] }
            , answer = Open
            , details = \_ -> False
            , optionDetails = shown
        }
        |> Query.fromHtml


cardWithOptionDetails : Snapshot.Card
cardWithOptionDetails =
    let
        card : Snapshot.Card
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
    let
        base : CardView.CardConfig Msg
        base =
            ViewFixtures.cardConfig OtherMsg
    in
    CardView.card
        { base
            | position = 2
            , card = Fixtures.cardWithDetail
            , place = place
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
            , Query.find [ tag "textarea" ] >> Query.has [ attribute (Html.Attributes.placeholder "Or type an answer") ]
            ]
