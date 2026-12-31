module Page.Guide.TrendsTest exposing (captions, suite)

import Expect
import Page.Guide.Samples exposing (sample, sampleNamed, shown)
import Test exposing (Test, describe, test)
import Test.Html.Query as Query
import Test.Html.Selector exposing (class, containing, exactText, tag)
import TestQuery exposing (dataPart)


{-| The section's samples, in the order the guide draws them.
-}
captions : List String
captions =
    [ "trends"
    , "trends, without any story"
    , "trends, of a project without any story"
    ]


suite : Test
suite =
    describe "Guide.view"
        [ test "the Trends section holds its three samples, in a wide block" <|
            \_ ->
                shown
                    |> Query.find [ class "samples-wide", containing [ sampleNamed "trends" ] ]
                    |> Query.findAll [ tag "figure" ]
                    |> Expect.all
                        [ Query.count (Expect.equal 3)
                        , sample 0 "trends"
                        , sample 1 "trends, without any story"
                        , sample 2 "trends, of a project without any story"
                        ]
        , test "the trends sample charts each metric, with made-up stories as dots" <|
            \_ ->
                shown
                    |> Query.find [ sampleNamed "trends" ]
                    |> Expect.all
                        [ Query.findAll [ dataPart "metric" ] >> Query.count (Expect.equal 4)
                        , Query.findAll [ dataPart "dot" ] >> Query.count (Expect.atLeast 8)
                        ]
        , test "the other says there is no finished story" <|
            \_ ->
                shown
                    |> Query.find [ sampleNamed "trends, without any story" ]
                    |> Query.has [ exactText "No finished stories yet" ]
        , test "the last names the project and offers the others" <|
            \_ ->
                shown
                    |> Query.find [ sampleNamed "trends, of a project without any story" ]
                    |> Expect.all
                        [ Query.has [ exactText "No finished stories of gone yet" ]
                        , Query.findAll [ tag "option" ] >> Query.count (Expect.equal 3)
                        ]
        ]
