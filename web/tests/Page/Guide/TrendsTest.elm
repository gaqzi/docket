module Page.Guide.TrendsTest exposing (captions, suite)

import Expect exposing (Expectation)
import Html.Attributes
import Page.Guide.Samples exposing (sample, sampleNamed, shown)
import Test exposing (Test, describe, test)
import Test.Html.Query as Query
import Test.Html.Selector exposing (Selector, attribute, class, containing, disabled, exactText, tag)
import TestQuery exposing (dataPart)


{-| The section's samples, in the order the guide draws them.
-}
captions : List String
captions =
    [ "trends"
    , "trends, without any story"
    , "trends, of a project without any story"
    , "trends, with few stories"
    , "trends, too early to tell"
    , "trends, with all that stand out"
    , "trends, of a project no session can be started in"
    , "trends, today so far"
    , "trends, of a day there is not"
    ]


suite : Test
suite =
    describe "Guide.view"
        [ test "the Trends section holds its nine samples, in a wide block" <|
            \_ ->
                shown
                    |> Query.find [ class "samples-wide", containing [ sampleNamed "trends" ] ]
                    |> Query.findAll [ tag "figure" ]
                    |> Expect.all
                        [ Query.count (Expect.equal 9)
                        , sample 0 "trends"
                        , sample 1 "trends, without any story"
                        , sample 2 "trends, of a project without any story"
                        , sample 3 "trends, with few stories"
                        , sample 4 "trends, too early to tell"
                        , sample 5 "trends, with all that stand out"
                        , sample 6 "trends, of a project no session can be started in"
                        , sample 7 "trends, today so far"
                        , sample 8 "trends, of a day there is not"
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
        , test "a sample that stands out has Discuss off for an id docket can't send, and says why" <|
            \_ ->
                shown
                    |> Query.find [ sampleNamed "trends, with all that stand out" ]
                    |> Query.find [ tag "button", attribute (Html.Attributes.attribute "aria-label" "Discuss sh 7") ]
                    |> Query.has [ disabled True, attribute (Html.Attributes.title "docket can't send this id to a session") ]
        , test "the samples of the box show each heading, each mark and each thing it can say" <|
            \_ ->
                let
                    says : String -> List Selector -> Query.Single msg -> Expectation
                    says caption selectors =
                        Query.find [ sampleNamed caption ] >> Query.find [ dataPart "verdict" ] >> Query.has selectors
                in
                shown
                    |> Expect.all
                        [ says "trends" [ exactText "Got worse", exactText "worse", exactText "better", exactText "not judged", exactText "+35% 116 of 120" ]
                        , says "trends, with few stories" [ exactText "All systems nominal", exactText "too early to tell, 2 of 30 stories have it", exactText "Few stories: 97 of 120." ]
                        , says "trends, too early to tell" [ exactText "Too early to tell", exactText "29 of the 30 stories it takes to compare." ]
                        ]
        ]
