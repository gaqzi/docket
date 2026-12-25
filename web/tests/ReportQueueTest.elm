module ReportQueueTest exposing (suite)

{-| The queue of reports filed and not yet confirmed, driven through the page:
what is stored, read and uploaded, and what the list of unsent reports shows.
-}

import Api
import Expect exposing (Expectation)
import Fixtures
import Html.Attributes
import Json.Decode as Decode exposing (Decoder)
import Json.Encode as Encode
import Main
import Outbox
import Sync
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (Selector, attribute, disabled, exactText, id, tag)


suite : Test
suite =
    describe "the queue of reports"
        [ filing
        , sending
        , conflicts
        , replies
        , retries
        , twoQueues
        , listing
        , puttingBack
        , discarding
        , theStore
        , aRestoredPage
        , theList
        , thePageCommit
        ]


filing : Test
filing =
    describe "filing"
        [ test "empties the text and the files and keeps the box open" <|
            \_ ->
                apply (fileWith "slow on bus" [ "shot.png" ]) Fixtures.fresh
                    |> viewing
                    |> Query.find [ id "report-box" ]
                    |> Expect.all
                        [ Query.find [ id "report-text" ] >> Query.has [ attribute (Html.Attributes.value "") ]
                        , Query.find [ id "report-files" ] >> Query.has [ attribute (Html.Attributes.value "") ]
                        , Query.hasNot [ exactText "shot.png" ]
                        ]
        , test "stores the report and then reads it to send it" <|
            \_ ->
                opsAlong (fileWith "slow on bus" [ "shot.png" ]) Fixtures.fresh
                    |> Expect.equal [ [], [], [], [ Put first "slow on bus" [ "shot.png" ], Read first ] ]
        , test "stores the picked files as they are" <|
            \_ ->
                apply (boxWith "slow on bus" [ "shot.png" ]) Fixtures.fresh
                    |> putField (Decode.field "files" (Decode.list Decode.value))
                    |> Result.map (List.map (Encode.encode 0))
                    |> Expect.equal (Ok [ """{"name":"shot.png","bytes":"BYTES-OF-shot.png"}""" ])
        , test "stores the page snapshot with the scroll it was filed at" <|
            \_ ->
                apply (boxWith "slow on bus" []) Fixtures.fresh
                    |> putField (Decode.field "page" Decode.string)
                    |> Result.andThen (Decode.decodeString Main.reportDecoder >> Result.mapError Decode.errorToString)
                    |> Result.map .scroll
                    |> Expect.equal (Ok scroll)
        , test "a later report's snapshot holds neither the snapshot nor the files of an earlier one" <|
            \_ ->
                apply
                    (fileWith "first words" [ "one.png" ]
                        ++ [ Main.ReportRead first (Outbox.Found { page = "SNAPSHOT-OF-FIRST", refPage = Nothing, files = [ attachment "one.png" ] }) ]
                        ++ [ Main.ReportTyped "second words" ]
                    )
                    Fixtures.fresh
                    |> putField (Decode.field "page" Decode.string)
                    |> Expect.all
                        [ Result.map (String.contains "first words") >> Expect.equal (Ok True)
                        , Result.map (String.contains "SNAPSHOT-OF-FIRST") >> Expect.equal (Ok False)
                        , Result.map (String.contains "BYTES-OF") >> Expect.equal (Ok False)
                        ]
        , test "the model holds no file" <|
            \_ ->
                apply (fileWith "slow on bus" [ "shot.png" ]) Fixtures.fresh
                    |> Main.encodeModel
                    |> Encode.encode 0
                    |> Expect.all
                        [ String.contains "shot.png" >> Expect.equal True
                        , String.contains "BYTES-OF" >> Expect.equal False
                        ]
        , test "a report of files only is filed" <|
            \_ ->
                opsAlong (fileWith "" [ "shot.png" ]) Fixtures.fresh
                    |> List.concat
                    |> Expect.equal [ Put first "" [ "shot.png" ], Read first ]
        , describe "nothing is filed"
            (List.map
                (\( name, msgs ) ->
                    test name <|
                        \_ ->
                            apply msgs Fixtures.fresh
                                |> Expect.all
                                    [ \m -> Main.reportStoreFor m (Main.ReportScrolled scroll) |> Expect.equal []
                                    , apply [ Main.ReportScrolled scroll ] >> entriesShow []
                                    ]
                )
                [ ( "from a box holding blank text and no file", boxWith "  " [] )
                , ( "with the box closed", [] )
                ]
            )
        , test "a report filed while another is out is stored and waits its turn" <|
            \_ ->
                opsAlong (fileWith "one" [] ++ fileWith "two" []) Fixtures.fresh
                    |> List.concat
                    |> Expect.equal [ Put first "one" [], Read first, Put second "two" [] ]
        , test "a number is not used again once its report is filed" <|
            \_ ->
                opsAlong (fileWith "one" [] ++ answered first (Outbox.Filed "r25") ++ fileWith "two" []) Fixtures.fresh
                    |> List.concat
                    |> Expect.equal [ Put first "one" [], Read first, Remove first, Put second "two" [], Read second ]
        ]


sending : Test
sending =
    describe "sending"
        [ test "the report read from the store is posted with its page, id and a 120 s timeout" <|
            \_ ->
                apply (fileWith "slow on bus" [ "shot.png" ]) Fixtures.fresh
                    |> (\m -> Main.reportUploadFor m (read first "SNAPSHOT" [ "shot.png" ]))
                    |> Maybe.map sortHeaders
                    |> Expect.equal
                        (Just
                            { url = "/api/reports"
                            , headers = [ ( "Docket-Change", first ), ( "Docket-Page", "page-1" ) ]
                            , timeout = 120000
                            , text = "slow on bus"
                            , page = "SNAPSHOT"
                            , files = [ "shot.png" ]
                            }
                        )
        , describe "a record holding both forms of the page is posted with its reference form"
            (List.map
                (\( name, msgs, report ) ->
                    test name <|
                        \_ ->
                            apply msgs Fixtures.fresh
                                |> (\m -> Main.reportUploadFor m (readBoth report))
                                |> Maybe.map .page
                                |> Expect.equal (Just "REFERENCE")
                )
                [ ( "for a report this page filed", fileWith "slow on bus" [ "shot.png" ], first )
                , ( "for a report found in storage after a reload", [ listed [ "slow on bus" ] ], "old-page:r1" )
                ]
            )
        , describe "nothing is posted"
            (List.map
                (\( name, msgs, msg ) ->
                    test name <|
                        \_ ->
                            apply msgs Fixtures.fresh
                                |> (\m -> Main.reportUploadFor m msg)
                                |> Expect.equal Nothing
                )
                [ ( "for a report behind the one out", fileWith "one" [] ++ fileWith "two" [], found second )
                , ( "for a report already filed", fileWith "one" [] ++ answered first (Outbox.Filed "r25"), found first )
                , ( "when the store no longer holds it", fileWith "one" [], Main.ReportRead first Outbox.Gone )
                , ( "when the store could not be read", fileWith "one" [], Main.ReportRead first Outbox.Unread )
                ]
            )
        , test "reading the report out stores nothing" <|
            \_ ->
                apply (fileWith "one" []) Fixtures.fresh
                    |> (\m -> Main.reportStoreFor m (found first))
                    |> Expect.equal []
        , test "a report gone from the store leaves the list and the next is read" <|
            \_ ->
                apply (fileWith "one" [] ++ fileWith "two" []) Fixtures.fresh
                    |> Expect.all
                        [ \m -> ops m (Main.ReportRead first Outbox.Gone) |> Expect.equal [ Read second ]
                        , apply [ Main.ReportRead first Outbox.Gone ] >> entriesShow [ ( "two", "Sending…" ) ]
                        ]
        , test "a store that cannot be read is tried again after the wait, as a failed send is" <|
            \_ ->
                apply (fileWith "one" [] ++ [ Main.ReportRead first Outbox.Unread ]) Fixtures.fresh
                    |> Expect.all
                        [ entriesShow [ ( "one", "Waiting for a connection" ) ]
                        , \m -> ops m Main.RetryTicked |> Expect.equal [ Read first ]
                        ]
        ]


{-| Docket cannot rebuild the cards a reference form names, and answers 409.
-}
conflicts : Test
conflicts =
    describe "a 409 to a report sent by reference"
        [ test "reads the report again at once, still shown as sending" <|
            \_ ->
                apply (fileWith "one" [] ++ [ readBoth first ]) Fixtures.fresh
                    |> Expect.all
                        [ \m -> ops m (replied first conflict) |> Expect.equal [ Read first ]
                        , apply [ replied first conflict ] >> entriesShow [ ( "one", "Sending…" ) ]
                        ]
        , test "stores the record again with the whole page only and posts that page under the same id" <|
            \_ ->
                apply conflicted Fixtures.fresh
                    |> Expect.all
                        [ \m -> ops m (readBoth first) |> Expect.equal [ Put first "slow on bus" [ "shot.png" ] ]
                        , \m ->
                            Main.reportStoreFor m (readBoth first)
                                |> List.map (Decode.decodeValue (Decode.field "put" (Decode.map2 Tuple.pair (Decode.field "page" Decode.string) (Decode.maybe (Decode.field "refPage" Decode.value)))))
                                |> Expect.equal [ Ok ( "WHOLE", Nothing ) ]
                        , \m ->
                            Main.reportUploadFor m (readBoth first)
                                |> Maybe.map (\u -> ( List.sort u.headers, u.page ))
                                |> Expect.equal (Just ( [ ( "Docket-Change", first ), ( "Docket-Page", "page-1" ) ], "WHOLE" ))
                        ]
        , test "still posts the whole page when the store could not be read at once" <|
            \_ ->
                apply (conflicted ++ [ Main.ReportRead first Outbox.Unread, Main.RetryTicked ]) Fixtures.fresh
                    |> (\m -> Main.reportUploadFor m (readBoth first))
                    |> Maybe.map .page
                    |> Expect.equal (Just "WHOLE")
        , describe "lists the report as refused when the whole page is refused too, and reads the next"
            (List.map
                (\( name, reply ) ->
                    test name <|
                        \_ ->
                            apply (fileWith "one" [] ++ fileWith "two" [] ++ [ readBoth first, replied first conflict, readBoth first ]) Fixtures.fresh
                                |> Expect.all
                                    [ \m -> ops m (replied first reply) |> Expect.equal [ Read second ]
                                    , apply [ replied first reply ] >> entriesShow [ ( "one", "Not filed: no" ), ( "two", "Sending…" ) ]
                                    ]
                )
                [ ( "for a refusal", Outbox.Refused "no" )
                , ( "for another 409", Outbox.Conflicted "no" )
                ]
            )
        , test "to a record holding only the whole page lists the report as refused" <|
            \_ ->
                apply (fileWith "one" [] ++ [ found first ]) Fixtures.fresh
                    |> Expect.all
                        [ \m -> ops m (replied first conflict) |> Expect.equal []
                        , apply [ replied first conflict ] >> entriesShow [ ( "one", "Not filed: page names thread c2 that docket does not have" ) ]
                        ]
        , test "leaves the next report to be sent by reference" <|
            \_ ->
                apply (fileWith "one" [] ++ fileWith "two" [] ++ [ readBoth first, replied first conflict, readBoth first, replied first (Outbox.Filed "r25") ]) Fixtures.fresh
                    |> (\m -> Main.reportUploadFor m (readBoth second))
                    |> Maybe.map .page
                    |> Expect.equal (Just "REFERENCE")
        ]


replies : Test
replies =
    describe "a reply"
        [ test "a filed report leaves the list, shows its number and leaves the store" <|
            \_ ->
                apply (fileWith "slow on bus" [] ++ [ found first ]) Fixtures.fresh
                    |> Expect.all
                        [ \m -> ops m (replied first (Outbox.Filed "r25")) |> Expect.equal [ Remove first ]
                        , apply [ replied first (Outbox.Filed "r25") ]
                            >> Expect.all
                                [ entriesShow []
                                , viewing >> Query.find [ id "report-notice" ] >> Query.has [ exactText "Filed r25" ]
                                ]
                        ]
        , describe "the next report is read, in the order filed"
            (List.map
                (\( name, msgs, expected ) ->
                    test name <|
                        \_ ->
                            opsAlong msgs (apply (fileWith "one" [] ++ fileWith "two" [] ++ fileWith "three" []) Fixtures.fresh)
                                |> List.concat
                                |> Expect.equal expected
                )
                [ ( "after each is filed"
                  , answered first (Outbox.Filed "r1") ++ answered second (Outbox.Filed "r2") ++ answered third (Outbox.Filed "r3")
                  , [ Remove first, Read second, Remove second, Read third, Remove third ]
                  )
                , ( "after one is refused, passing over it"
                  , answered first (Outbox.Refused "too big") ++ answered second (Outbox.Filed "r2")
                  , [ Read second, Remove second, Read third ]
                  )
                ]
            )
        , test "a refused report stays in the list with the server's text" <|
            \_ ->
                apply (fileWith "too big" [] ++ answered first (Outbox.Refused "attachments over 32 MiB")) Fixtures.fresh
                    |> entriesShow [ ( "too big", "Not filed: attachments over 32 MiB" ) ]
        , test "a reply with no id, from a report recorded before ids, is the oldest entry's" <|
            \_ ->
                apply (fileWith "one" [] ++ fileWith "two" [] ++ [ replied "" (Outbox.Filed "r25") ]) Fixtures.fresh
                    |> entriesShow [ ( "two", "Sending…" ) ]
        ]


retries : Test
retries =
    describe "a failed attempt"
        [ test "shows every report not refused as waiting and touches no storage" <|
            \_ ->
                apply (fileWith "refused" [] ++ answered first (Outbox.Refused "no") ++ fileWith "two" [] ++ fileWith "three" [] ++ [ found second ]) Fixtures.fresh
                    |> Expect.all
                        [ \m -> ops m (replied second Outbox.Failed) |> Expect.equal []
                        , apply [ replied second Outbox.Failed ]
                            >> entriesShow
                                [ ( "refused", "Not filed: no" )
                                , ( "two", "Waiting for a connection" )
                                , ( "three", "Waiting for a connection" )
                                ]
                        ]
        , describe "is read again once the wait ends"
            (List.map
                (\row ->
                    test (String.fromInt (List.length row.earlier + 1) ++ " failures wait " ++ String.fromInt row.wait ++ " s") <|
                        \_ ->
                            apply (fileWith "one" [] ++ failedAfter row.earlier) Fixtures.fresh
                                |> opsAlong (List.repeat row.wait Main.RetryTicked)
                                |> Expect.equal (List.repeat (row.wait - 1) [] ++ [ [ Read first ] ])
                )
                [ { earlier = [], wait = 1 }
                , { earlier = [ 1 ], wait = 2 }
                , { earlier = [ 1, 2 ], wait = 4 }
                , { earlier = [ 1, 2, 4 ], wait = 8 }
                , { earlier = [ 1, 2, 4, 8 ], wait = 10 }
                , { earlier = [ 1, 2, 4, 8, 10 ], wait = 10 }
                ]
            )
        , test "is posted again under the same id, and shown as sending" <|
            \_ ->
                apply (fileWith "one" [] ++ answered first Outbox.Failed ++ [ Main.RetryTicked ]) Fixtures.fresh
                    |> Expect.all
                        [ \m ->
                            Main.reportUploadFor m (found first)
                                |> Maybe.map (.headers >> List.sort)
                                |> Expect.equal (Just [ ( "Docket-Change", first ), ( "Docket-Page", "page-1" ) ])
                        , entriesShow [ ( "one", "Sending…" ) ]
                        ]
        , describe "the wait starts again at 1 s after a reply that is not a failure"
            (List.map
                (\( name, reply ) ->
                    test name <|
                        \_ ->
                            apply
                                (fileWith "one" []
                                    ++ fileWith "two" []
                                    ++ failedAfter [ 1 ]
                                    ++ List.repeat 2 Main.RetryTicked
                                    ++ answered first reply
                                    ++ answered second Outbox.Failed
                                )
                                Fixtures.fresh
                                |> (\m -> ops m Main.RetryTicked)
                                |> Expect.equal [ Read second ]
                )
                [ ( "filed", Outbox.Filed "r25" ), ( "refused", Outbox.Refused "no" ) ]
            )
        , test "a report filed during the wait is stored and not read" <|
            \_ ->
                apply (fileWith "one" [] ++ answered first Outbox.Failed ++ boxWith "two" []) Fixtures.fresh
                    |> (\m -> ops m (Main.ReportScrolled scroll))
                    |> Expect.equal [ Put second "two" [] ]
        , test "a tick with nothing waiting reads nothing" <|
            \_ ->
                apply (fileWith "one" []) Fixtures.fresh
                    |> (\m -> ops m Main.RetryTicked)
                    |> Expect.equal []
        ]


twoQueues : Test
twoQueues =
    describe "reports and changes queue apart"
        [ test "a pick is sent at once while a report is out" <|
            \_ ->
                apply (boardShown :: fileWith "one" []) Fixtures.fresh
                    |> (\m -> Main.requestsFor m pick)
                    |> Expect.equal [ pickRequest ]
        , test "a report is read at once while a pick is out" <|
            \_ ->
                opsAlong (fileWith "one" []) (apply [ boardShown, pick ] Fixtures.fresh)
                    |> List.concat
                    |> Expect.equal [ Put first "one" [], Read first ]
        , test "one tick ends the wait of both" <|
            \_ ->
                apply ([ boardShown, pick, Main.ChangeReplied "page-1:1" Sync.Failed ] ++ fileWith "one" [] ++ answered first Outbox.Failed) Fixtures.fresh
                    |> Expect.all
                        [ \m -> Main.requestsFor m Main.RetryTicked |> Expect.equal [ pickRequest ]
                        , \m -> ops m Main.RetryTicked |> Expect.equal [ Read first ]
                        ]
        ]


listing : Test
listing =
    describe "the reports found in the store"
        [ test "are listed oldest first and the oldest is read" <|
            \_ ->
                Expect.all
                    [ \m -> ops m (listed [ "slow on bus", "and again" ]) |> Expect.equal [ Read "old-page:r1" ]
                    , apply [ listed [ "slow on bus", "and again" ] ]
                        >> entriesShow [ ( "slow on bus", "Sending…" ), ( "and again", "Sending…" ) ]
                    ]
                    Fixtures.fresh
        , test "go in front of those filed on this page, which are not listed twice" <|
            \_ ->
                apply (fileWith "new" []) Fixtures.fresh
                    |> Expect.all
                        [ \m -> ops m listedWithOwn |> Expect.equal []
                        , apply [ listedWithOwn ] >> entriesShow [ ( "old", "Sending…" ), ( "new", "Sending…" ) ]
                        ]
        , test "wait out a retry wait" <|
            \_ ->
                apply (fileWith "new" [] ++ answered first Outbox.Failed) Fixtures.fresh
                    |> (\m -> ops m (listed [ "old" ]))
                    |> Expect.equal []
        , test "when there are none, nothing is listed or read" <|
            \_ ->
                Expect.all
                    [ \m -> ops m (listed []) |> Expect.equal []
                    , apply [ listed [] ] >> entriesShow []
                    ]
                    Fixtures.fresh
        , test "a report kept across a reload is posted under its own id by this page, and shows its number when filed" <|
            \_ ->
                apply [ listed [ "slow on bus" ] ] Fixtures.fresh
                    |> Expect.all
                        [ \m ->
                            Main.reportUploadFor m (found "old-page:r1")
                                |> Maybe.map (\u -> ( List.sort u.headers, u.text ))
                                |> Expect.equal (Just ( [ ( "Docket-Change", "old-page:r1" ), ( "Docket-Page", "page-1" ) ], "slow on bus" ))
                        , apply (answered "old-page:r1" (Outbox.Filed "r25"))
                            >> viewing
                            >> Query.find [ id "report-notice" ]
                            >> Query.has [ exactText "Filed r25" ]
                        ]
        ]


puttingBack : Test
puttingBack =
    describe "Put back"
        [ test "reads the report from the store" <|
            \_ ->
                apply refused Fixtures.fresh
                    |> (\m -> ops m (Main.ReportPutBack first))
                    |> Expect.equal [ Read first ]
        , describe "puts the text and files back in the box and takes the report out of the list and the store"
            (List.map
                (\( name, before ) ->
                    test name <|
                        \_ ->
                            apply (refused ++ before ++ [ Main.ReportPutBack first ]) Fixtures.fresh
                                |> Expect.all
                                    [ \m -> ops m (read first "SNAPSHOT" [ "shot.png" ]) |> Expect.equal [ Remove first ]
                                    , \m -> Main.reportUploadFor m (read first "SNAPSHOT" [ "shot.png" ]) |> Expect.equal Nothing
                                    , apply [ read first "SNAPSHOT" [ "shot.png" ] ]
                                        >> Expect.all
                                            [ entriesShow []
                                            , viewing >> Query.find [ id "report-text" ] >> Query.has [ attribute (Html.Attributes.value "too big") ]
                                            , viewing >> Query.find [ id "report-box" ] >> Query.has [ exactText "shot.png" ]
                                            ]
                                    ]
                )
                [ ( "into the open empty box", [] )
                , ( "into the closed box, opening it", [ Main.ReportClosed ] )
                ]
            )
        , test "filing it again makes a new entry" <|
            \_ ->
                opsAlong [ Main.ReportScrolled scroll ] (apply (refused ++ [ Main.ReportPutBack first, read first "SNAPSHOT" [ "shot.png" ] ]) Fixtures.fresh)
                    |> Expect.equal [ [ Put second "too big" [ "shot.png" ], Read second ] ]
        , describe "does nothing while the box holds something"
            (List.map
                (\( name, held ) ->
                    test name <|
                        \_ ->
                            apply (refused ++ [ held ]) Fixtures.fresh
                                |> Expect.all
                                    [ \m -> ops m (Main.ReportPutBack first) |> Expect.equal []
                                    , viewing >> putBackButton >> Query.has [ disabled True ]
                                    ]
                )
                [ ( "text", Main.ReportTyped "next one" )
                , ( "files", Main.ReportFilesPicked [ attachment "next.png" ] )
                ]
            )
        , describe "changes nothing when the box got something while the store was read"
            (List.map
                (\( name, held ) ->
                    test name <|
                        \_ ->
                            apply (refused ++ [ Main.ReportPutBack first, held ]) Fixtures.fresh
                                |> Expect.all
                                    [ \m -> ops m (read first "SNAPSHOT" [ "shot.png" ]) |> Expect.equal []
                                    , apply [ read first "SNAPSHOT" [ "shot.png" ] ]
                                        >> Expect.all
                                            [ entriesShow [ ( "too big", "Not filed: no" ) ]
                                            , viewing >> Query.find [ id "report-box" ] >> Query.hasNot [ exactText "shot.png" ]
                                            ]
                                    ]
                )
                [ ( "text", Main.ReportTyped "next one" )
                , ( "files", Main.ReportFilesPicked [ attachment "next.png" ] )
                ]
            )
        ]


discarding : Test
discarding =
    describe "Discard"
        [ test "takes the report out of the list and the store" <|
            \_ ->
                apply refused Fixtures.fresh
                    |> Expect.all
                        [ \m -> ops m (Main.ReportDiscarded first) |> Expect.equal [ Remove first ]
                        , apply [ Main.ReportDiscarded first ] >> entriesShow []
                        ]
        ]


theStore : Test
theStore =
    describe "the store"
        [ describe "is listed at the start of the board's and the backlog's page only"
            (List.map
                (\( name, flags, expected ) ->
                    test name <|
                        \_ ->
                            Main.reportStoreAtStart flags
                                |> List.map (Encode.encode 0)
                                |> Expect.equal expected
                )
                [ ( "the board", { page = "page-1", pageBuild = "build-1", pageCommit = "abc123", report = Nothing, view = "board", unsent = Nothing, touch = False, connection = Fixtures.connection }, [ """{"list":true}""" ] )
                , ( "the backlog", { page = "page-1", pageBuild = "build-1", pageCommit = "abc123", report = Nothing, view = "backlog", unsent = Nothing, touch = False, connection = Fixtures.connection }, [ """{"list":true}""" ] )
                , ( "a restored report", { page = "page-1", pageBuild = "build-1", pageCommit = "abc123", report = Just "r1", view = "board", unsent = Nothing, touch = False, connection = Fixtures.connection }, [] )
                , ( "the style guide", { page = "page-1", pageBuild = "build-1", pageCommit = "abc123", report = Nothing, view = "style-guide", unsent = Nothing, touch = False, connection = Fixtures.connection }, [] )
                ]
            )
        , describe "answers as a message"
            (List.map
                (\( name, json, expected ) ->
                    test name <|
                        \_ ->
                            Decode.decodeString Decode.value json
                                |> Result.map Main.reportStoredMsg
                                |> Expect.equal (Ok expected)
                )
                [ ( "the reports listed"
                  , """{"listed":[{"id":"a:r1","text":"one","files":["shot.png"]},{"id":"a:r2","text":"two","files":[]}]}"""
                  , Main.ReportsListed [ { id = "a:r1", text = "one", files = [ "shot.png" ] }, { id = "a:r2", text = "two", files = [] } ]
                  )
                , ( "a record found, its files named by their name"
                  , """{"read":{"id":"a:r1","found":{"page":"SNAPSHOT","files":[{"name":"shot.png","bytes":"BYTES-OF-shot.png"}]}}}"""
                  , read "a:r1" "SNAPSHOT" [ "shot.png" ]
                  )
                , ( "a record holding both forms of the page"
                  , """{"read":{"id":"a:r1","found":{"page":"WHOLE","refPage":"REFERENCE","files":[{"name":"shot.png","bytes":"BYTES-OF-shot.png"}]}}}"""
                  , readBoth "a:r1"
                  )
                , ( "a record gone", """{"read":{"id":"a:r1","gone":true}}""", Main.ReportRead "a:r1" Outbox.Gone )
                , ( "a record unread", """{"read":{"id":"a:r1","unread":true}}""", Main.ReportRead "a:r1" Outbox.Unread )
                , ( "anything else", """{"surprise":1}""", Main.NoOp )
                ]
            )
        ]


aRestoredPage : Test
aRestoredPage =
    describe "a page restored from a report"
        [ test "shows the saved entries" <|
            \_ ->
                restored
                    |> entriesShow [ ( "too big", "Not filed: no" ), ( "two", "Sending…" ) ]
        , describe "stores, reads and posts nothing for them"
            (List.map
                (\( name, msg ) ->
                    test name <|
                        \_ ->
                            restored
                                |> Expect.all
                                    [ \m -> ops m msg |> Expect.equal []
                                    , \m -> Main.reportUploadFor m msg |> Expect.equal Nothing
                                    ]
                )
                [ ( "on a tick", Main.RetryTicked )
                , ( "on a read", found second )
                , ( "on a reply", replied second (Outbox.Filed "r25") )
                , ( "on Put back", Main.ReportPutBack first )
                , ( "on Discard", Main.ReportDiscarded first )
                ]
            )
        , describe "drops the saved entries when the owner acts on the list"
            (List.map
                (\( name, msg ) ->
                    test name <|
                        \_ ->
                            apply [ msg ] restored
                                |> entriesShow []
                )
                [ ( "Put back", Main.ReportPutBack first )
                , ( "Discard", Main.ReportDiscarded first )
                ]
            )
        , test "filing there drops the saved entries and stores and sends the new one" <|
            \_ ->
                apply (boxWith "new" []) restored
                    |> Expect.all
                        [ \m -> ops m (Main.ReportScrolled scroll) |> Expect.equal [ Put "page-2:r1" "new" [], Read "page-2:r1" ]
                        , apply [ Main.ReportScrolled scroll ] >> entriesShow [ ( "new", "Sending…" ) ]
                        ]
        ]


theList : Test
theList =
    describe "the list of unsent reports"
        [ test "is not drawn when there is none" <|
            \_ ->
                apply [ Main.ReportOpened ] Fixtures.fresh
                    |> viewing
                    |> Query.hasNot [ dataPiece "unsent-reports" ]
        , test "is headed Not sent yet" <|
            \_ ->
                apply (fileWith "one" []) Fixtures.fresh
                    |> viewing
                    |> Query.find [ dataPiece "unsent-reports" ]
                    |> Expect.all
                        [ Query.has [ attribute (Html.Attributes.attribute "data-state" "default") ]
                        , Query.find [ dataPart "title" ] >> Query.has [ exactText "Not sent yet" ]
                        ]
        , describe "names each report by its first 80 characters"
            (List.map
                (\( name, ( typed, files ), shown ) ->
                    test name <|
                        \_ ->
                            apply (fileWith typed files) Fixtures.fresh
                                |> entriesShow [ ( shown, "Sending…" ) ]
                )
                [ ( "of a text of 80", ( String.repeat 80 "a", [] ), String.repeat 80 "a" )
                , ( "of a text of 81", ( String.repeat 80 "a" ++ "b", [] ), String.repeat 80 "a" )
                , ( "of its text when it has files too", ( "one", [ "shot.png" ] ), "one" )
                , ( "of its file names when the text is blank", ( "  ", [ "shot.png", "log.txt" ] ), "shot.png, log.txt" )
                , ( "of long file names", ( "", [ String.repeat 81 "n" ] ), String.repeat 80 "n" )
                ]
            )
        , test "offers Put back and Discard on a refused report only" <|
            \_ ->
                apply (refused ++ fileWith "two" []) Fixtures.fresh
                    |> viewing
                    |> Query.findAll [ dataPart "report" ]
                    |> Expect.all
                        [ Query.index 0 >> Query.find [ dataPart "put-back" ] >> Query.has [ tag "button", exactText "Put back" ]
                        , Query.index 0 >> Query.find [ dataPart "discard" ] >> Query.has [ tag "button", exactText "Discard" ]
                        , Query.index 1 >> Query.hasNot [ dataPart "put-back" ]
                        , Query.index 1 >> Query.hasNot [ dataPart "discard" ]
                        ]
        , test "Put back is enabled while the box is empty" <|
            \_ ->
                apply refused Fixtures.fresh
                    |> viewing
                    |> putBackButton
                    |> Query.hasNot [ disabled True ]
        , describe "its buttons name the report"
            (List.map
                (\( name, part, msg ) ->
                    test name <|
                        \_ ->
                            apply refused Fixtures.fresh
                                |> viewing
                                |> Query.find [ dataPart part ]
                                |> Event.simulate Event.click
                                |> Event.expect msg
                )
                [ ( "Put back", "put-back", Main.ReportPutBack first )
                , ( "Discard", "discard", Main.ReportDiscarded first )
                ]
            )
        , test "sits in the open box directly after Cancel" <|
            \_ ->
                apply (fileWith "one" []) Fixtures.fresh
                    |> viewing
                    |> Query.find [ id "report-box" ]
                    |> Query.children []
                    |> Expect.all
                        [ Query.index -2 >> Query.has [ id "report-cancel" ]
                        , Query.index -1 >> Query.has [ dataPiece "unsent-reports" ]
                        ]
        , test "is listed outside the bar when the box is closed" <|
            \_ ->
                apply (fileWith "one" [] ++ [ Main.ReportClosed ]) Fixtures.fresh
                    |> viewing
                    |> Expect.all
                        [ Query.findAll [ dataPiece "unsent-reports" ] >> Query.count (Expect.equal 1)
                        , Query.findAll [ dataPiece "bar" ] >> Query.count (Expect.equal 1)
                        , Query.find [ dataPiece "bar" ] >> Query.hasNot [ dataPiece "unsent-reports" ]
                        ]
        , test "a box holding files leaves the file input's value alone" <|
            \_ ->
                apply (boxWith "" [ "shot.png" ]) Fixtures.fresh
                    |> viewing
                    |> Query.find [ id "report-files" ]
                    |> Query.hasNot [ attribute (Html.Attributes.value "") ]
        , test "is kept in the page's saved model, refusals included" <|
            \_ ->
                apply (refused ++ fileWith "two" []) Fixtures.fresh
                    |> Main.encodeModel
                    |> Decode.decodeValue Main.modelDecoder
                    |> Result.map (entriesShow [ ( "too big", "Not filed: no" ), ( "two", "Sending…" ) ])
                    |> Result.withDefault (Expect.fail "the model did not decode")
        ]


{-| Fixtures.fresh is a page served at commit abc123.
-}
thePageCommit : Test
thePageCommit =
    describe "the commit of the page a report is filed from"
        [ test "is stored as commit in the whole and the by-reference form of the page" <|
            \_ ->
                apply (boxWith "cards jump" []) Fixtures.fresh
                    |> commitsStored
                    |> Expect.equal (Ok [ "abc123", "abc123" ])
        , test "is sent unchanged when a page served at a later commit sends the kept report" <|
            \_ ->
                apply (boxWith "cards jump" []) Fixtures.fresh
                    |> storedPages
                    |> Result.map
                        (\( page, refPage ) ->
                            let
                                kept : Main.Msg
                                kept =
                                    Main.ReportRead "old-page:r1" (Outbox.Found { page = page, refPage = Just refPage, files = [] })
                            in
                            apply [ listed [ "cards jump" ] ] servedLater
                                |> (\m -> Main.reportUploadFor m kept)
                                |> Maybe.map (.page >> commitOf)
                        )
                    |> Expect.equal (Ok (Just (Ok "abc123")))
        , test "is the open page's when a refused report is put back in the box and filed again" <|
            \_ ->
                apply (boxWith "too big" []) Fixtures.fresh
                    |> storedPages
                    |> Result.andThen
                        (\( page, refPage ) ->
                            let
                                kept : Main.Msg
                                kept =
                                    Main.ReportRead "old-page:r1" (Outbox.Found { page = page, refPage = Just refPage, files = [] })
                            in
                            apply
                                [ listed [ "too big" ]
                                , kept
                                , replied "old-page:r1" (Outbox.Refused "no")
                                , Main.ReportPutBack "old-page:r1"
                                , kept
                                ]
                                servedLater
                                |> commitsStored
                        )
                    |> Expect.equal (Ok [ "def456", "def456" ])
        , test "is the open page's when a report is filed while looking at a restored one" <|
            \_ ->
                let
                    report : Result String Main.Report
                    report =
                        Fixtures.filedPage scroll Fixtures.fresh
                            |> Decode.decodeValue Main.reportDecoder
                            |> Result.mapError Decode.errorToString
                in
                Main.init { page = "page-2", pageBuild = "build-1", pageCommit = "def456", report = Just "r1", view = "board", unsent = Nothing, touch = False, connection = Fixtures.connection }
                    |> Tuple.first
                    |> apply (Main.ReportLoaded report :: boxWith "still broken" [])
                    |> commitsStored
                    |> Expect.equal (Ok [ "def456", "def456" ])
        , test "is not part of the model a report carries" <|
            \_ ->
                Main.encodeModel Fixtures.fresh
                    |> Encode.encode 0
                    |> String.contains "abc123"
                    |> Expect.equal False
        ]


{-| A page served at commit def456, with nothing filed on it.
-}
servedLater : Main.Model
servedLater =
    Main.init { page = "page-2", pageBuild = "build-1", pageCommit = "def456", report = Nothing, view = "board", unsent = Nothing, touch = False, connection = Fixtures.connection }
        |> Tuple.first


{-| The whole and the by-reference page that filing what the box holds would store.
-}
storedPages : Main.Model -> Result String ( String, String )
storedPages =
    putField (Decode.map2 Tuple.pair (Decode.field "page" Decode.string) (Decode.field "refPage" Decode.string))


commitOf : String -> Result String String
commitOf page =
    Decode.decodeString (Decode.field "commit" Decode.string) page
        |> Result.mapError (\_ -> "the page holds no commit")


{-| The commit in each of the two stored pages.
-}
commitsStored : Main.Model -> Result String (List String)
commitsStored model =
    storedPages model
        |> Result.andThen
            (\( page, refPage ) -> Result.map2 (\whole reference -> [ whole, reference ]) (commitOf page) (commitOf refPage))


type Op
    = ListAll
    | Put String String (List String)
    | Read String
    | Remove String
    | Unknown


opDecoder : Decoder Op
opDecoder =
    Decode.oneOf
        [ Decode.field "put"
            (Decode.map3 Put
                (Decode.field "id" Decode.string)
                (Decode.field "text" Decode.string)
                (Decode.field "files" (Decode.list (Decode.field "name" Decode.string)))
            )
        , Decode.map Read (Decode.field "read" Decode.string)
        , Decode.map Remove (Decode.field "remove" Decode.string)
        , Decode.map (\_ -> ListAll) (Decode.field "list" Decode.bool)
        ]


ops : Main.Model -> Main.Msg -> List Op
ops m msg =
    Main.reportStoreFor m msg
        |> List.map (\value -> Decode.decodeValue opDecoder value |> Result.withDefault Unknown)


{-| The store operations each message causes, applying them one after another.
-}
opsAlong : List Main.Msg -> Main.Model -> List (List Op)
opsAlong msgs m =
    List.foldl (\msg ( model, soFar ) -> ( apply [ msg ] model, ops model msg :: soFar )) ( m, [] ) msgs
        |> Tuple.second
        |> List.reverse


{-| A field of the record that filing what the box holds would store.
-}
putField : Decoder a -> Main.Model -> Result String a
putField field m =
    case Main.reportStoreFor m (Main.ReportScrolled scroll) of
        put :: _ ->
            Decode.decodeValue (Decode.field "put" field) put
                |> Result.mapError Decode.errorToString

        [] ->
            Err "nothing was stored"


apply : List Main.Msg -> Main.Model -> Main.Model
apply msgs m =
    List.foldl (\msg acc -> Main.update msg acc |> Tuple.first) m msgs


viewing : Main.Model -> Query.Single Main.Msg
viewing m =
    Main.view m |> Query.fromHtml


entriesShow : List ( String, String ) -> Main.Model -> Expectation
entriesShow expected m =
    viewing m
        |> Query.findAll [ dataPart "report" ]
        |> Expect.all
            (Query.count (Expect.equal (List.length expected))
                :: List.indexedMap
                    (\i ( name, state ) ->
                        Query.index i
                            >> Expect.all
                                [ Query.find [ dataPart "text" ] >> Query.has [ exactText name ]
                                , Query.find [ dataPart "state" ] >> Query.has [ exactText state ]
                                ]
                    )
                    expected
            )


putBackButton : Query.Single Main.Msg -> Query.Single Main.Msg
putBackButton =
    Query.find [ dataPart "put-back" ]


dataPart : String -> Selector
dataPart name =
    attribute (Html.Attributes.attribute "data-part" name)


dataPiece : String -> Selector
dataPiece name =
    attribute (Html.Attributes.attribute "data-piece" name)


attachment : String -> Outbox.Attachment
attachment name =
    { name = name
    , value = Encode.object [ ( "name", Encode.string name ), ( "bytes", Encode.string ("BYTES-OF-" ++ name) ) ]
    }


boxWith : String -> List String -> List Main.Msg
boxWith typed files =
    [ Main.ReportOpened, Main.ReportTyped typed, Main.ReportFilesPicked (List.map attachment files) ]


fileWith : String -> List String -> List Main.Msg
fileWith typed files =
    boxWith typed files ++ [ Main.ReportScrolled scroll ]


read : String -> String -> List String -> Main.Msg
read report page files =
    Main.ReportRead report (Outbox.Found { page = page, refPage = Nothing, files = List.map attachment files })


{-| A read of a record holding both forms of the page, and one file.
-}
readBoth : String -> Main.Msg
readBoth report =
    Main.ReportRead report (Outbox.Found { page = "WHOLE", refPage = Just "REFERENCE", files = [ attachment "shot.png" ] })


conflict : Outbox.Reply
conflict =
    Outbox.Conflicted "page names thread c2 that docket does not have"


{-| A report sent by reference and answered 409.
-}
conflicted : List Main.Msg
conflicted =
    fileWith "slow on bus" [ "shot.png" ] ++ [ readBoth first, replied first conflict ]


found : String -> Main.Msg
found report =
    read report "SNAPSHOT" []


replied : String -> Outbox.Reply -> Main.Msg
replied =
    Main.ReportReplied


{-| The report read from the store, and docket's answer to it.
-}
answered : String -> Outbox.Reply -> List Main.Msg
answered report reply =
    [ found report, replied report reply ]


{-| The first report failing, then once more after each of these waits.
-}
failedAfter : List Int -> List Main.Msg
failedAfter waits =
    answered first Outbox.Failed
        ++ List.concatMap (\wait -> List.repeat wait Main.RetryTicked ++ answered first Outbox.Failed) waits


refused : List Main.Msg
refused =
    fileWith "too big" [ "shot.png" ] ++ answered first (Outbox.Refused "no")


listed : List String -> Main.Msg
listed texts =
    Main.ReportsListed
        (List.indexedMap (\i typed -> { id = "old-page:r" ++ String.fromInt (i + 1), text = typed, files = [] }) texts)


listedWithOwn : Main.Msg
listedWithOwn =
    Main.ReportsListed
        [ { id = "old-page:r1", text = "old", files = [] }, { id = first, text = "new", files = [] } ]


{-| Another page, "page-2", restored from a report taken while one report was
refused and another out.
-}
restored : Main.Model
restored =
    let
        live : Main.Model
        live =
            apply (refused ++ fileWith "two" []) Fixtures.fresh

        report : Result String Main.Report
        report =
            Fixtures.filedPage scroll live
                |> Decode.decodeValue Main.reportDecoder
                |> Result.mapError Decode.errorToString
    in
    Main.init { page = "page-2", pageBuild = "build-1", pageCommit = "abc123", report = Just "r1", view = "board", unsent = Nothing, touch = False, connection = Fixtures.connection }
        |> Tuple.first
        |> apply [ Main.ReportLoaded report ]


scroll : Main.Scroll
scroll =
    { x = 1.5, y = 20 }


first : String
first =
    "page-1:r1"


second : String
second =
    "page-1:r2"


third : String
third =
    "page-1:r3"


sortHeaders : { a | headers : List ( String, String ) } -> { a | headers : List ( String, String ) }
sortHeaders upload =
    { upload | headers = List.sort upload.headers }


boardShown : Main.Msg
boardShown =
    Main.BoardLoaded Nothing (Ok Fixtures.board)


pick : Main.Msg
pick =
    Main.AnswerPressed "c1" "8080"


pickRequest : Api.Request
pickRequest =
    Api.answerRequest "page-1" "page-1:1" "c1" "8080"
