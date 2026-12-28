module Page.Guide.ConnectionLineTest exposing (captions, suite)

import Expect
import Page.Guide.Samples exposing (byCaption, linesRead, shown)
import Test exposing (Test, describe, test)
import Test.Html.Query as Query
import Test.Html.Selector exposing (class, exactText, tag)
import TestQuery exposing (dataPiece)


{-| The section's samples, in the order the guide draws them.
-}
captions : List String
captions =
    [ "no connection"
    , "changes not sent"
    ]


suite : Test
suite =
    describe "Guide.view"
        [ test "the last section, Connection line, shows the line with its Reload button" <|
            \_ ->
                shown
                    |> Expect.all
                        [ Query.findAll [ tag "h3" ] >> Query.index -1 >> Query.has [ exactText "Connection line" ]
                        , byCaption "no connection"
                            >> Query.find [ class "guide-flow" ]
                            >> Query.find [ dataPiece "sync" ]
                            >> Query.children []
                            >> Expect.all
                                [ Query.count (Expect.equal 4)
                                , Query.index 0 >> Query.has [ exactText "No connection since 15:34: the board may be out of date. " ]
                                , Query.index 1 >> Query.has [ tag "br" ]
                                , Query.index 2 >> Query.has [ tag "button", exactText "Reload" ]
                                , Query.index 3 >> Query.has [ exactText " (text you have typed but not sent is lost)" ]
                                ]
                        ]
        , test "the Connection line section holds its two samples" <|
            \_ ->
                shown
                    |> Query.children []
                    |> Query.index 38
                    |> Query.findAll [ tag "figure" ]
                    |> Query.count (Expect.equal 2)
        , test "the changes not sent sample is the line saying two changes are on their way, with no Reload" <|
            \_ ->
                shown
                    |> byCaption "changes not sent"
                    |> Query.find [ class "guide-flow" ]
                    |> Query.find [ dataPiece "sync" ]
                    |> Query.children []
                    |> linesRead [ "Sending 2 changes…" ]
        ]
