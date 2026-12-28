module Page.Guide.SendTest exposing (captions, suite)

import Expect
import Page.Guide.Samples exposing (byCaption, disabledAttribute, shown)
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (class, exactText, tag)
import TestQuery exposing (dataPart, dataPiece, dataState)


{-| The section's samples, in the order the guide draws them.
-}
captions : List String
captions =
    [ "with answers"
    , "nothing answered"
    , "sending answers"
    , "send refused"
    ]


suite : Test
suite =
    describe "Guide.view"
        [ test "the send samples are the send piece with and without answers" <|
            \_ ->
                shown
                    |> Expect.all
                        [ byCaption "with answers" >> Query.find [ dataPiece "send" ] >> Query.has [ dataState "with answers" ]
                        , byCaption "with answers" >> Query.find [ tag "button" ] >> Expect.all [ Query.has [ exactText "Send 1 answer" ], Query.hasNot [ disabledAttribute ] ]
                        , byCaption "nothing answered" >> Query.find [ dataPiece "send" ] >> Query.has [ dataState "nothing answered" ]
                        , byCaption "nothing answered" >> Query.find [ tag "button" ] >> Expect.all [ Query.has [ exactText "Send 0 answers" ], Query.has [ disabledAttribute ] ]
                        ]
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
        ]
