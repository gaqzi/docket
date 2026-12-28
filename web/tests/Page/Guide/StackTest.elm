module Page.Guide.StackTest exposing (captions, suite)

import Expect
import Json.Encode as Encode
import Page.Guide.Samples exposing (byCaption, shown)
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (exactText, tag, text)
import TestQuery exposing (dataPart, dataPiece, dataState, openAttribute)


{-| The section's samples, in the order the guide draws them.
-}
captions : List String
captions =
    [ "inactive"
    , "active"
    , "waiting"
    , "waiting, long message"
    , "briefing folded"
    , "briefing open"
    , "waiting, open"
    ]


suite : Test
suite =
    describe "Guide.view"
        [ test "the stack samples are stacks in the state their caption names, one of three answered" <|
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
        ]


cardStates : Query.Single msg -> Expect.Expectation
cardStates =
    Query.findAll [ dataPiece "card" ]
        >> Expect.all
            [ Query.index 0 >> Query.has [ dataState "answered, picked" ]
            , Query.index 1 >> Query.has [ dataState "open" ]
            , Query.index 2 >> Query.has [ dataState "open" ]
            ]
