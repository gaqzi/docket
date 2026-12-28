module Page.Guide.FeedTest exposing (captions, suite)

import Expect
import Html.Attributes
import Page.Guide.Samples exposing (sample, sampleNamed, shown)
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, class, containing, exactText, tag, text)
import TestQuery exposing (dataPart, dataPiece, dataState)


{-| The section's samples, in the order the guide draws them.
-}
captions : List String
captions =
    [ "feed"
    , "feed, nothing to read"
    ]


suite : Test
suite =
    describe "Guide.view"
        [ test "the Feed section holds its two samples, in a wide block" <|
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
        ]


feedSample : Query.Single ()
feedSample =
    shown |> Query.find [ sampleNamed "feed" ]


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
