module Page.Guide.StackTest exposing (captions, suite)

import Expect
import Page.Guide.Samples exposing (byCaption, shown)
import Test exposing (Test, describe, test)
import Test.Html.Query as Query
import Test.Html.Selector exposing (class, exactText, tag, text)
import TestQuery exposing (dataPart, dataPiece, dataPlace, dataState, openAttribute)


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
    , "briefing active"
    , "topic"
    , "follow-up"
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
        , test "the active briefing sample is an active stack whose briefing is the one marked, and no card is" <|
            \_ ->
                shown
                    |> byCaption "briefing active"
                    |> Query.find [ dataPiece "stack" ]
                    |> Expect.all
                        [ Query.has [ dataState "active" ]
                        , Query.find [ dataPart "briefing" ] >> Query.has [ dataPlace "focused" ]
                        , Query.findAll [ dataPiece "card", dataPlace "focused" ] >> Query.count (Expect.equal 0)
                        ]
        , test "the topic sample is a heading over two indented sources, and a third that is not" <|
            \_ ->
                shown
                    |> byCaption "topic"
                    |> Query.find [ dataPiece "stack" ]
                    |> Expect.all
                        [ Query.find [ dataPart "topic" ] >> Query.has [ exactText "sh-3: Ship the cart" ]
                        , Query.findAll [ class "under-topic" ] >> Query.count (Expect.equal 2)
                        , Query.findAll [ dataPart "source" ] >> Query.count (Expect.equal 3)
                        ]
        , test "the follow-up sample is a thread, an indented follow-up of another source under its own line, and the first source's name and first line again, with nothing to fold" <|
            \_ ->
                shown
                    |> byCaption "follow-up"
                    |> Query.find [ dataPiece "stack" ]
                    |> Expect.all
                        [ Query.findAll [ dataPart "source" ] >> Query.count (Expect.equal 3)
                        , Query.findAll [ class "follow-up" ] >> Query.count (Expect.equal 1)
                        , Query.findAll [ dataPart "source" ]
                            >> Query.index 0
                            >> Expect.all
                                [ Query.hasNot [ class "follow-up" ]
                                , Query.find [ dataPart "source-name" ] >> Query.has [ exactText "story-1" ]
                                , Query.has [ dataPart "first-line" ]
                                ]
                        , Query.findAll [ dataPart "source" ]
                            >> Query.index 1
                            >> Expect.all
                                [ Query.has [ class "follow-up" ]
                                , Query.find [ dataPart "source-name" ] >> Query.has [ exactText "story-2" ]
                                , Query.has [ dataPart "first-line" ]
                                ]
                        , Query.findAll [ dataPart "source" ]
                            >> Query.index 2
                            >> Expect.all
                                [ Query.hasNot [ class "follow-up" ]
                                , Query.find [ dataPart "source-name" ] >> Query.has [ exactText "story-1" ]
                                , Query.has [ dataPart "first-line" ]
                                , Query.findAll [ tag "summary", dataPart "source-line" ] >> Query.count (Expect.equal 0)
                                ]
                        ]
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
        ]


cardStates : Query.Single msg -> Expect.Expectation
cardStates =
    Query.findAll [ dataPiece "card" ]
        >> Expect.all
            [ Query.index 0 >> Query.has [ dataState "answered, picked" ]
            , Query.index 1 >> Query.has [ dataState "open" ]
            , Query.index 2 >> Query.has [ dataState "open" ]
            ]
