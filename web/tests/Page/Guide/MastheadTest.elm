module Page.Guide.MastheadTest exposing (captions, suite)

import Expect
import Page.Guide.Samples exposing (byCaption, linesRead, shown)
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (exactText, tag)
import TestQuery exposing (dataPart, dataPiece)


{-| The section's samples, in the order the guide draws them.
-}
captions : List String
captions =
    [ "masthead"
    , "notifications off"
    , "notifications on"
    , "notifications refused"
    , "notifications blocked"
    ]


suite : Test
suite =
    describe "Guide.view"
        [ test "the masthead sample is the masthead piece with a summary of sample counts" <|
            \_ ->
                shown
                    |> byCaption "masthead"
                    |> Query.find [ dataPiece "masthead" ]
                    |> Expect.all
                        [ Query.find [ dataPart "summary" ] >> Query.has [ exactText "2 stacks: 2 open, 2 answered, 1 parked" ]
                        , Query.findAll [ tag "h1" ] >> Query.count (Expect.equal 0)
                        ]
        , test "the Masthead section holds its five samples, and the Bar section follows it" <|
            \_ ->
                shown
                    |> Query.children []
                    |> Expect.all
                        [ Query.index 12 >> Query.findAll [ tag "figure" ] >> Query.count (Expect.equal 5)
                        , Query.index 13 >> Query.has [ tag "h3", exactText "Bar" ]
                        ]
        , describe "a notifications sample is a masthead whose button says whether they are on, with why a press was refused under it"
            (List.map
                (\( caption, says, refusals ) ->
                    test caption <|
                        \_ ->
                            shown
                                |> byCaption caption
                                |> Query.find [ dataPiece "masthead" ]
                                |> Expect.all
                                    [ Query.findAll [ tag "button" ] >> Query.count (Expect.equal 1)
                                    , Query.find [ dataPart "notify" ] >> Query.has [ tag "button", exactText says ]
                                    , Query.findAll [ dataPart "refused" ] >> linesRead refusals
                                    , Query.hasNot [ dataPart "blocked" ]
                                    ]
                )
                [ ( "notifications off", "Notify me", [] )
                , ( "notifications on", "Notifying this device", [] )
                , ( "notifications refused", "Notify me", [ "Not applied: docket is stopping" ] )
                ]
            )
        , test "the notifications blocked sample is a masthead that says the browser blocks them, with no button" <|
            \_ ->
                shown
                    |> byCaption "notifications blocked"
                    |> Query.find [ dataPiece "masthead" ]
                    |> Expect.all
                        [ Query.find [ dataPart "blocked" ] >> Query.has [ exactText "Notifications are blocked for docket in this browser" ]
                        , Query.findAll [ tag "button" ] >> Query.count (Expect.equal 0)
                        , Query.hasNot [ dataPart "refused" ]
                        ]
        , describe "a press on a notifications sample's button sends the guide's one message, which changes nothing"
            (List.map
                (\caption ->
                    test caption <|
                        \_ ->
                            shown
                                |> byCaption caption
                                |> Query.find [ dataPart "notify" ]
                                |> Event.simulate Event.click
                                |> Event.expect ()
                )
                [ "notifications off", "notifications on", "notifications refused" ]
            )
        ]
