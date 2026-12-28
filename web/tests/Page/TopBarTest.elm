module Page.TopBarTest exposing (suite)

import Expect
import Html.Attributes
import Page.TopBar as TopBar
import Test exposing (Test, describe, test)
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, exactText, id, tag)
import TestQuery exposing (dataPart)


type alias Msg =
    Never


suite : Test
suite =
    describe "TopBar"
        [ mastheadSuite
        , noticeSuite
        ]


mastheadSuite : Test
mastheadSuite =
    describe "Piece.masthead"
        [ test "it is data-piece masthead with no heading, which is the bar's" <|
            \_ ->
                mastheadIn (Just { stacks = 2, open = 2, answered = 2, parked = 1 })
                    |> Expect.all
                        [ Query.has [ attribute (Html.Attributes.attribute "data-piece" "masthead") ]
                        , Query.findAll [ tag "h1" ] >> Query.count (Expect.equal 0)
                        ]
        , describe "the summary reads"
            (List.map
                (\( counts, line ) ->
                    test line <|
                        \_ ->
                            mastheadIn (Just counts)
                                |> Query.find [ dataPart "summary" ]
                                |> Query.has [ exactText line ]
                )
                [ ( { stacks = 0, open = 0, answered = 0, parked = 0 }, "0 stacks: 0 open, 0 answered, 0 parked" )
                , ( { stacks = 1, open = 1, answered = 0, parked = 0 }, "1 stack: 1 open, 0 answered, 0 parked" )
                , ( { stacks = 2, open = 4, answered = 5, parked = 6 }, "2 stacks: 4 open, 5 answered, 6 parked" )
                ]
            )
        , test "with no counts it shows no summary" <|
            \_ ->
                mastheadIn Nothing
                    |> Query.findAll [ dataPart "summary" ]
                    |> Query.count (Expect.equal 0)
        ]


noticeSuite : Test
noticeSuite =
    describe "Piece.notice"
        [ test "it is report-notice, data-piece notice, data-state default, holding the text" <|
            \_ ->
                TopBar.notice "Filed r1"
                    |> Query.fromHtml
                    |> Query.has
                        [ id "report-notice"
                        , attribute (Html.Attributes.attribute "data-piece" "notice")
                        , attribute (Html.Attributes.attribute "data-state" "default")
                        , exactText "Filed r1"
                        ]
        ]


mastheadIn : Maybe { stacks : Int, open : Int, answered : Int, parked : Int } -> Query.Single Msg
mastheadIn counts =
    TopBar.masthead counts
        |> Query.fromHtml
