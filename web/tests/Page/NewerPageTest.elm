module Page.NewerPageTest exposing (suite)

import Connection.SnapshotReads as SnapshotReads
import Dict
import Expect
import Fixtures exposing (emptyBoard)
import Html.Attributes
import Http
import Json.Decode as Decode
import Main
import Page.Page as Page
import State.Snapshot as Snapshot
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (Selector, attribute, exactText, tag)
import TestPage exposing (apply, flags, viewing)


{-| TestPage.fresh is the page "build-1".
-}
suite : Test
suite =
    describe "a newer build of the page"
        [ describe "a board reply that names the page served"
            (List.map
                (\( name, response, expected ) ->
                    test name <|
                        \_ ->
                            TestPage.boardResponse response
                                |> Expect.equal expected
                )
                [ ( "a 200 of the whole board carries the name with the board loaded"
                  , Http.GoodStatus_ (served 200) """{"whole":true,"seq":1,"sessions":[]}"""
                  , Page.SnapshotReadsMsg (SnapshotReads.PageServed "build-2" (SnapshotReads.BoardLoaded Nothing (Ok noCards)))
                  )
                , ( "a 200 of the changes carries the name with the board changed"
                  , Http.GoodStatus_ (served 200) """{"seq":1,"sessions":[]}"""
                  , Page.SnapshotReadsMsg (SnapshotReads.PageServed "build-2" (SnapshotReads.BoardChanged Nothing noCards))
                  )
                , ( "a 304 carries the name with the board unchanged"
                  , Http.BadStatus_ (served 304) ""
                  , Page.SnapshotReadsMsg (SnapshotReads.PageServed "build-2" SnapshotReads.BoardUnchanged)
                  )
                , ( "a 500 is a failed load, whatever it names"
                  , Http.BadStatus_ (served 500) ""
                  , TestPage.boardLoadedWith Nothing (Err (Http.BadStatus 500))
                  )
                ]
            )
        , describe "the reload bar shows while the latest page named is not this one"
            (List.map
                (\( name, msgs, bars ) ->
                    test name <|
                        \_ ->
                            apply msgs (Main.init { flags | pageBuild = "build-1" } |> Tuple.first)
                                |> viewing
                                |> Query.findAll [ reloadPiece ]
                                |> Query.count (Expect.equal bars)
                )
                [ ( "a reply naming another page shows it", [ Page.SnapshotReadsMsg (SnapshotReads.PageServed "build-2" loadedRead) ], 1 )
                , ( "a reply naming this page shows none", [ Page.SnapshotReadsMsg (SnapshotReads.PageServed "build-1" loadedRead) ], 0 )
                , ( "an unchanged board naming another page shows it", [ loaded, Page.SnapshotReadsMsg (SnapshotReads.PageServed "build-2" SnapshotReads.BoardUnchanged) ], 1 )
                , ( "a later reply naming this page takes it away", [ Page.SnapshotReadsMsg (SnapshotReads.PageServed "build-2" loadedRead), Page.SnapshotReadsMsg (SnapshotReads.PageServed "build-1" SnapshotReads.BoardUnchanged) ], 0 )
                , ( "a later reply naming no page leaves it", [ Page.SnapshotReadsMsg (SnapshotReads.PageServed "build-2" loadedRead), Page.SnapshotReadsMsg SnapshotReads.BoardUnchanged ], 1 )
                ]
            )
        , test "the bar warns that unsent text is lost, around a button that reads Reload" <|
            \_ ->
                offering
                    |> viewing
                    |> Query.find [ reloadPiece ]
                    |> Expect.all
                        [ Query.has [ tag "div", attribute (Html.Attributes.attribute "data-state" "default") ]
                        , Query.children [] >> Query.count (Expect.equal 4)
                        , Query.children [] >> Query.index 0 >> Query.has [ exactText "A newer version is ready. " ]
                        , Query.children [] >> Query.index 1 >> Query.has [ tag "br" ]
                        , Query.children [] >> Query.index 2 >> Query.has [ tag "button", exactText "Reload", attribute (Html.Attributes.attribute "data-reload" "") ]
                        , Query.children [] >> Query.index 3 >> Query.has [ exactText " (text you have typed but not sent is lost)" ]
                        ]
        , test "pressing Reload asks for the reload" <|
            \_ ->
                offering
                    |> viewing
                    |> Query.find [ reloadPiece ]
                    |> Query.find [ tag "button" ]
                    |> Event.simulate Event.click
                    |> Event.expect Page.ReloadPressed
        , test "pressing the rest of the bar does nothing" <|
            \_ ->
                offering
                    |> viewing
                    |> Query.find [ reloadPiece ]
                    |> Event.simulate Event.click
                    |> Event.toResult
                    |> Expect.err
        , describe "the reporter area keeps a place for the bar, so the parts beside it are not redrawn"
            (List.map
                (\( name, model ) ->
                    test name <|
                        \_ ->
                            viewing model
                                |> Query.children []
                                |> Query.index 0
                                |> Query.children []
                                |> Query.count (Expect.equal 7)
                )
                [ ( "with no newer page", TestPage.fresh )
                , ( "with a newer page", offering )
                ]
            )
        , test "a reply naming a page draws its board and is recorded as the reply alone" <|
            \_ ->
                offering
                    |> (\model -> ( model.board, Page.messages model ))
                    |> Expect.equal ( Fixtures.board, [ "BoardLoaded" ] )
        , test "an unchanged board naming a page is not recorded" <|
            \_ ->
                apply [ Page.SnapshotReadsMsg (SnapshotReads.PageServed "build-2" SnapshotReads.BoardUnchanged) ] TestPage.fresh
                    |> Page.messages
                    |> Expect.equal []
        , test "pressing reload is not recorded" <|
            \_ ->
                apply [ Page.ReloadPressed ] TestPage.fresh
                    |> Page.messages
                    |> Expect.equal []
        , test "a report's saved model brings no reload bar to the page restoring it" <|
            \_ ->
                case Decode.decodeValue Page.modelDecoder (Page.encodeModel offering) of
                    Ok saved ->
                        Main.init { flags | page = "page-2", pageBuild = "build-1", report = Just "r1" }
                            |> Tuple.first
                            |> apply
                                [ Page.ReportLoaded (Ok { messages = [], scroll = { x = 0, y = 0 }, model = Just saved })
                                , Page.SnapshotReadsMsg (SnapshotReads.PageServed "build-1" loadedRead)
                                ]
                            |> viewing
                            |> Query.findAll [ reloadPiece ]
                            |> Query.count (Expect.equal 0)

                    Err error ->
                        Expect.fail (Decode.errorToString error)
        ]


loaded : Page.Msg
loaded =
    Page.SnapshotReadsMsg loadedRead


loadedRead : SnapshotReads.Msg
loadedRead =
    SnapshotReads.BoardLoaded Nothing (Ok Fixtures.board)


{-| A page that has heard of a newer one.
-}
offering : Page.Model
offering =
    apply [ Page.SnapshotReadsMsg (SnapshotReads.PageServed "build-2" loadedRead) ] TestPage.fresh


noCards : Snapshot.Snapshot
noCards =
    emptyBoard


{-| A reply's metadata naming the page "build-2"; elm/http lowercases header
names.
-}
served : Int -> Http.Metadata
served status =
    { url = "/api/snapshot", statusCode = status, statusText = "", headers = Dict.fromList [ ( "docket-page-build", "build-2" ) ] }


reloadPiece : Selector
reloadPiece =
    attribute (Html.Attributes.attribute "data-piece" "reload")
