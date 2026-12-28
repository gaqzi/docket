module Page.Guide.BoardTest exposing (captions, lanesCaptions, suite)

import Expect
import Page.Guide.Samples exposing (byCaption, linesRead, shown)
import Test exposing (Test, describe, test)
import Test.Html.Query as Query
import Test.Html.Selector exposing (class, exactText)
import TestQuery exposing (dataPart, dataPiece, dataState)


{-| The section's samples, in the order the guide draws them.
-}
captions : List String
captions =
    [ "default"
    , "removed"
    , "removed, not sent yet"
    , "remove refused"
    ]


{-| The Lanes section's samples, in the order the guide draws them.
-}
lanesCaptions : List String
lanesCaptions =
    [ "two projects"
    ]


suite : Test
suite =
    describe "Guide.view"
        [ test "the board sample holds one project heading and two stacks, one inactive and one active" <|
            \_ ->
                shown
                    |> byCaption "default"
                    |> Expect.all
                        [ Query.find [ dataPiece "board" ] >> Query.has [ dataState "default" ]
                        , Query.findAll [ dataPart "project" ] >> Query.count (Expect.equal 1)
                        , Query.find [ dataPart "project" ] >> Query.has [ exactText "docket" ]
                        , Query.findAll [ dataPiece "stack" ] >> Query.count (Expect.equal 2)
                        , Query.findAll [ dataPiece "stack" ] >> Query.index 0 >> Query.has [ dataState "inactive" ]
                        , Query.findAll [ dataPiece "stack" ] >> Query.index 1 >> Query.has [ dataState "active" ]
                        ]
        , test "the Lanes sample holds two boards, docket then shop, with the first's stack active and the second's inactive" <|
            \_ ->
                shown
                    |> byCaption "two projects"
                    |> Expect.all
                        [ Query.find [ dataPiece "lanes" ] >> Query.has [ dataState "default" ]
                        , Query.find [ dataPiece "lanes" ] >> Query.findAll [ dataPiece "board" ] >> Query.count (Expect.equal 2)
                        , Query.findAll [ dataPiece "board" ] >> Query.index 0 >> Query.find [ dataPart "project" ] >> Query.has [ exactText "docket" ]
                        , Query.findAll [ dataPiece "board" ] >> Query.index 1 >> Query.find [ dataPart "project" ] >> Query.has [ exactText "shop" ]
                        , Query.findAll [ dataPiece "board" ] >> Query.index 0 >> Query.find [ dataPiece "stack" ] >> Query.has [ dataState "active" ]
                        , Query.findAll [ dataPiece "board" ] >> Query.index 1 >> Query.find [ dataPiece "stack" ] >> Query.has [ dataState "inactive" ]
                        ]
        , describe "a remove sample is a project with its removed line in the place of a stack"
            (List.map
                (\( caption, lines ) ->
                    test caption <|
                        \_ ->
                            shown
                                |> byCaption caption
                                |> Query.find [ dataPiece "board" ]
                                |> Expect.all
                                    [ Query.find [ dataPart "project" ] >> Query.has [ exactText "docket" ]
                                    , Query.hasNot [ dataPiece "stack" ]
                                    , Query.find [ class "board-stacks" ]
                                        >> Query.children []
                                        >> Expect.all
                                            [ Query.count (Expect.equal 1)
                                            , Query.index 0 >> Query.has [ dataPart "removed" ]
                                            ]
                                    , Query.find [ dataPart "removed" ] >> Query.children [] >> linesRead lines
                                    ]
                )
                [ ( "removed", [ "Removed session-a" ] )
                , ( "removed, not sent yet", [ "Removed session-a", "Not sent yet" ] )
                , ( "remove refused", [ "Removed session-a", "Not sent: docket is stopping" ] )
                ]
            )
        ]
