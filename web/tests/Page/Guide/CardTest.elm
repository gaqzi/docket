module Page.Guide.CardTest exposing (captions, suite)

import Expect
import Html.Attributes
import Page.Guide.Samples exposing (byCaption, disabledAttribute, shown)
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, class, containing, exactText, tag, text)
import TestQuery exposing (dataPart, dataPiece, dataPlace, dataState, openAttribute)


{-| The section's samples, in the order the guide draws them.
-}
captions : List String
captions =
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
    ]


suite : Test
suite =
    describe "Guide.view"
        [ test "each figure holds the card piece in the state its caption names" <|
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
