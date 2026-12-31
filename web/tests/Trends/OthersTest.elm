module Trends.OthersTest exposing (suite)

{-| The lines over the heading that say another project got worse, and lead
there.
-}

import Expect
import Json.Encode as Encode
import Page.Page as Page
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (exactText)
import TestPage exposing (viewing)
import TestQuery exposing (dataPart, dataPiece)
import Trends.DiscussTest exposing (showing, with, worse)
import Trends.TrendsTest exposing (openedAt)


suite : Test
suite =
    describe "Trends on another project that got worse"
        [ test "each has its line, which says \"too\" when the one shown got worse" <|
            \_ ->
                lines (showing (others [ "beta", "gamma" ]))
                    |> Expect.all
                        [ Query.count (Expect.equal 2)
                        , Query.index 0 >> Query.has [ exactText "beta got worse too" ]
                        , Query.index 1 >> Query.has [ exactText "gamma got worse too" ]
                        ]
        , test "without \"too\" when the one shown did not" <|
            \_ ->
                lines (showing (with [ ( "verdict", nominal ) ] (others [ "beta" ])))
                    |> Query.index 0
                    |> Query.has [ exactText "beta got worse" ]
        , test "stands before the box with the heading" <|
            \_ ->
                section (showing (others [ "beta" ]))
                    |> Query.children []
                    |> Expect.all
                        [ Query.index 1 >> Query.has [ dataPart "other" ]
                        , Query.index 2 >> Query.has [ dataPart "verdict" ]
                        ]
        , test "is there when the one shown has no story by the day" <|
            \_ ->
                lines (showing (with [ ( "days", Encode.list identity [] ) ] (others [ "beta" ])))
                    |> Query.count (Expect.equal 1)
        , test "pressing it asks for that project on the same day" <|
            \_ ->
                lines (showing (others [ "beta" ]))
                    |> Query.index 0
                    |> Event.simulate Event.click
                    |> Event.expect (Page.TrendsOpened { project = Just "beta", day = Nothing })
        , test "pressing it on a day of the address keeps that day" <|
            \_ ->
                lines (openedAt (Just "alpha") "2026-03-02" (others [ "beta" ]))
                    |> Query.index 0
                    |> Event.simulate Event.click
                    |> Event.expect (Page.TrendsOpened { project = Just "beta", day = Just "2026-03-02" })
        , test "is not there with none" <|
            \_ ->
                lines (showing worse)
                    |> Query.count (Expect.equal 0)
        ]


section : Page.Model -> Query.Single Page.Msg
section model =
    viewing model |> Query.find [ dataPiece "trends" ]


lines : Page.Model -> Query.Multiple Page.Msg
lines model =
    section model |> Query.findAll [ dataPart "other" ]


others : List String -> Encode.Value
others names =
    with [ ( "othersWorse", Encode.list Encode.string names ) ] worse


nominal : Encode.Value
nominal =
    Encode.object
        [ ( "heading", Encode.string "All systems nominal" )
        , ( "stories", Encode.int 120 )
        , ( "needed", Encode.int 30 )
        , ( "full", Encode.int 120 )
        , ( "lines", Encode.list identity [] )
        ]
