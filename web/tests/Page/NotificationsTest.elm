module Page.NotificationsTest exposing (suite)

{-| Notifications of new asks, driven through the page: the button in the
heading, what is asked of the shell, what the shell reports, and the change
that goes to docket.
-}

import Connection.Requests as Requests
import Expect exposing (Expectation)
import Fixtures
import Json.Decode as Decode
import Json.Encode as Encode
import Main
import Page.Page as Page
import Page.TopBar as TopBar
import State.Changes.SavedChanges as SavedChanges
import State.Snapshot as Snapshot
import Test exposing (Test, describe, test)
import Test.Html.Query as Query
import Test.Html.Selector as Selector
import TestPage exposing (apply, flags, viewing)
import TestQuery exposing (dataPart, dataPiece)
import Threads.Threads as Threads


suite : Test
suite =
    describe "notifications of new asks"
        [ describe "the button in the heading"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            apply row.msgs TestPage.fresh
                                |> row.check
                )
                [ { name = "offers to turn them on with no subscription", msgs = [ board 1 (Just []), found Nothing ], check = button "Notify me" }
                , { name = "offers to turn them on when docket does not hold the browser's subscription", msgs = [ board 1 (Just []), found (Just device) ], check = button "Notify me" }
                , { name = "offers to turn them on when the browser holds no subscription docket lists", msgs = [ board 1 (Just [ device.endpoint ]), found Nothing ], check = button "Notify me" }
                , { name = "offers to turn them on when docket holds another address", msgs = [ board 1 (Just [ "https://push.example/2" ]), found (Just device) ], check = button "Notify me" }
                , { name = "says they are on when browser and docket hold the same address", msgs = [ board 1 (Just [ "https://push.example/2", device.endpoint ]), found (Just device) ], check = button "Notifying this device" }
                , { name = "offers to turn them on once docket has forgotten the device", msgs = [ board 1 (Just [ device.endpoint ]), found (Just device), boardChanged 2 (Just []) ], check = button "Notify me" }
                , { name = "is not there before the shell reports", msgs = [ board 1 (Just []) ], check = noButton }
                , { name = "is not there where web push is unavailable", msgs = [ board 1 (Just []), report (Encode.object [ ( "found", Encode.null ) ]) ], check = noButton }
                , { name = "is not there on a board with no notifications", msgs = [ board 1 Nothing, found (Just device) ], check = noButton }
                , { name = "gives way to why when permission is refused already", msgs = [ board 1 (Just []), foundBlocked ], check = blocked }
                , { name = "says they stay on once the board lists the device turned on here", msgs = [ board 1 (Just []), found Nothing, turnedOn, landed 1 2, boardChanged 2 (Just [ device.endpoint ]) ], check = button "Notifying this device" }
                , { name = "is not there once a board at the same seq has no notifications", msgs = onDevice ++ [ board 1 Nothing ], check = noButton }
                , { name = "says nothing of a refused permission on a board with no notifications", msgs = [ board 1 Nothing, foundBlocked ], check = notBlocked }
                , { name = "is not there on Work, where the threads offer it", msgs = [ board 1 (Just []), found Nothing, Page.TabOpened "work" ], check = noNotifyOnThePage }
                , { name = "is not there on the backlog, where the threads offer it", msgs = [ board 1 (Just []), found Nothing, Page.TabOpened "backlog" ], check = noNotifyOnThePage }
                ]
            )
        , describe "a press asks the shell"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            TestPage.pushFor (apply row.msgs TestPage.fresh) (Page.TopBarMsg TopBar.NotifyPressed)
                                |> Maybe.map (Encode.encode 0)
                                |> Expect.equal (Just row.want)
                )
                [ { name = "to subscribe with docket's key while they are off", msgs = [ board 1 (Just []), found Nothing ], want = """{"on":"public-key"}""" }
                , { name = "to subscribe anew when docket has forgotten the browser's subscription", msgs = [ board 1 (Just []), found (Just device) ], want = """{"on":"public-key"}""" }
                , { name = "to end the subscription while they are on", msgs = onDevice, want = """{"off":true}""" }
                , { name = "to end the subscription while turning them on is still unsent", msgs = [ board 1 (Just []), found Nothing, turnedOn ], want = """{"off":true}""" }
                ]
            )
        , test "a press sends docket nothing until the browser has done its part" <|
            \_ ->
                Main.requestsFor (apply [ board 1 (Just []), found Nothing ] TestPage.fresh) (Page.TopBarMsg TopBar.NotifyPressed)
                    |> Expect.equal []
        , describe "what the shell reports is read from its port"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            Decode.decodeString Decode.value row.sent
                                |> Result.map TestPage.pushReportedMsg
                                |> Expect.equal (Ok row.want)
                )
                [ { name = "at start, with a subscription", sent = """{"found":{"blocked":false,"subscription":""" ++ deviceJson ++ "}}", want = Page.TopBarMsg (TopBar.PushFound (Just { blocked = False, endpoint = Just device.endpoint })) }
                , { name = "at start, with none and permission refused", sent = """{"found":{"blocked":true,"subscription":null}}""", want = Page.TopBarMsg (TopBar.PushFound (Just { blocked = True, endpoint = Nothing })) }
                , { name = "at start, where web push is unavailable", sent = """{"found":null}""", want = Page.TopBarMsg (TopBar.PushFound Nothing) }
                , { name = "a subscription made", sent = """{"turnedOn":""" ++ deviceJson ++ "}", want = Page.TopBarMsg (TopBar.PushTurnedOn device) }
                , { name = "a subscription ended", sent = """{"turnedOff":""" ++ deviceJson ++ "}", want = Page.TopBarMsg (TopBar.PushTurnedOff device) }
                , { name = "something else, which does nothing", sent = """{"other":1}""", want = Page.NoOp }
                ]
            )
        , describe "once the browser has done its part, the page shows it and tells docket"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            apply row.before TestPage.fresh
                                |> Expect.all
                                    [ \m -> Main.requestsFor m row.msg |> Expect.equal [ notifyRequest "page-1" 1 row.on ]
                                    , apply [ row.msg ] >> button row.label
                                    , apply [ row.msg ] >> syncLine (Just "Sending 1 change…")
                                    , apply [ row.msg, landed 1 2 ] >> button row.label
                                    , apply [ row.msg, landed 1 2 ] >> syncLine Nothing
                                    ]
                )
                [ { name = "turned on, before the board lists the device", before = [ board 1 (Just []), found Nothing ], msg = turnedOn, on = True, label = "Notifying this device" }
                , { name = "turned off, while the board still lists the device", before = onDevice, msg = turnedOff, on = False, label = "Notify me" }
                ]
            )
        , test "the change waits its turn behind a pick and is retried with the same id" <|
            \_ ->
                apply [ board 1 (Just []), found Nothing, Page.ThreadsMsg (Threads.AnswerPressed "c1" "8080") ] TestPage.fresh
                    |> Expect.all
                        [ \m -> Main.requestsFor m turnedOn |> Expect.equal []
                        , apply [ turnedOn ]
                            >> (\m -> Main.requestsFor m (landed 1 2))
                            >> Expect.equal [ notifyRequest "page-1" 2 True, Requests.boardRequest "page-1" 1 Nothing ]
                        , apply [ turnedOn, landed 1 2, failed 2 ]
                            >> (\m -> Main.requestsFor m Page.RetryTicked)
                            >> Expect.equal [ notifyRequest "page-1" 2 True ]
                        ]
        , describe "a change kept across a reload is shown as not yet sent and sent with its id"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            reloadAfter row.msg (apply row.before TestPage.fresh)
                                |> Expect.all
                                    [ \m -> Main.requestsFor m Page.Started |> Expect.equal [ notifyRequest "page-2" 1 row.on, Requests.boardRequest "page-2" 0 Nothing, Requests.backlogRequest "page-2" ]
                                    , apply row.after >> button row.label
                                    , apply row.after >> syncLine (Just "Sending 1 change…")
                                    ]
                )
                [ { name = "turning them on", before = [ board 1 (Just []), found Nothing ], msg = turnedOn, after = [ board 1 (Just []), found (Just device) ], on = True, label = "Notifying this device" }
                , { name = "turning them off", before = onDevice, msg = turnedOff, after = [ board 1 (Just [ device.endpoint ]), found Nothing ], on = False, label = "Notify me" }
                ]
            )
        , describe "a change docket refuses is no longer shown, and its reason is by the button"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            row.page
                                |> apply (refused "no such name" :: row.msgs)
                                |> Expect.all
                                    [ button "Notify me"
                                    , refusalByButton row.want
                                    , syncLine Nothing
                                    , viewing >> Query.findAll [ dataPiece "notice" ] >> Query.count (Expect.equal 0)
                                    ]
                )
                [ { name = "as it is refused", page = apply [ board 1 (Just []), found Nothing, turnedOn ] TestPage.fresh, msgs = [], want = Just "Not applied: no such name" }
                , { name = "through a change of the board", page = apply [ board 1 (Just []), found Nothing, turnedOn ] TestPage.fresh, msgs = [ boardChanged 2 (Just []) ], want = Just "Not applied: no such name" }
                , { name = "of a change stored before a reload"
                  , page = reloadAfter turnedOn (apply [ board 1 (Just []), found Nothing ] TestPage.fresh) |> apply [ board 1 (Just []), found (Just device) ]
                  , msgs = []
                  , want = Just "Not applied: no such name"
                  }
                , { name = "of turning them off", page = apply (onDevice ++ [ turnedOff ]) TestPage.fresh, msgs = [], want = Just "Not applied: no such name" }
                , { name = "until the next change", page = apply [ board 1 (Just []), found Nothing, turnedOn ] TestPage.fresh, msgs = [ turnedOn, landed 2 2, turnedOff, landed 3 3 ], want = Nothing }
                ]
            )
        , describe "on a page restored from a report, the owner's change discards the saved ones and is sent"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            Main.requestsFor (restored (apply [ board 1 (Just []), found Nothing, turnedOn, failed 1 ] TestPage.fresh)) row.msg
                                |> Expect.equal [ notifyRequest "page-1" 1 row.on ]
                )
                [ { name = "turning them on", msg = turnedOn, on = True }
                , { name = "turning them off", msg = turnedOff, on = False }
                ]
            )
        , describe "the saved page keeps what the button shows, and neither of the device's keys"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            Page.encodeModel row.page
                                |> Expect.all
                                    [ keysIn >> Expect.equal []
                                    , Decode.decodeValue Page.modelDecoder
                                        >> (\result ->
                                                case result of
                                                    Ok decoded ->
                                                        row.check decoded

                                                    Err error ->
                                                        Expect.fail (Decode.errorToString error)
                                           )
                                    ]
                )
                [ { name = "on", page = apply onDevice TestPage.fresh, check = button "Notifying this device" }
                , { name = "refused permission", page = apply [ board 1 (Just []), foundBlocked ] TestPage.fresh, check = blocked }
                , { name = "a change not yet sent", page = apply [ board 1 (Just []), found Nothing, turnedOn ] TestPage.fresh, check = button "Notifying this device" }
                , { name = "a change docket took that the board does not show yet", page = apply (onDevice ++ [ turnedOff, landed 1 2 ]) TestPage.fresh, check = button "Notify me" }
                , { name = "a stored change refused before a board", page = reloadAfter turnedOn (apply [ board 1 (Just []), found Nothing ] TestPage.fresh) |> apply [ refused "no such name" ], check = noButton }
                , { name = "docket's refusal", page = apply [ board 1 (Just []), found Nothing, turnedOn, refused "no such name" ] TestPage.fresh, check = refusalByButton (Just "Not applied: no such name") }
                ]
            )
        , test "the history a report lists holds no keys of a subscription made or ended" <|
            \_ ->
                apply [ turnedOn, turnedOff ] TestPage.fresh
                    |> Page.messages
                    |> Expect.equal [ "PushTurnedOn", "PushTurnedOff" ]
        ]


device : { endpoint : String, p256dh : String, auth : String }
device =
    { endpoint = "https://push.example/1", p256dh = "device-key", auth = "device-secret" }


{-| The device as the browser's subscription.toJSON() writes it.
-}
deviceJson : String
deviceJson =
    """{"endpoint":"https://push.example/1","expirationTime":null,"keys":{"p256dh":"device-key","auth":"device-secret"}}"""


boardOf : Int -> Maybe (List String) -> Snapshot.Snapshot
boardOf seq devices =
    let
        base : Snapshot.Snapshot
        base =
            Fixtures.board
    in
    { base | seq = seq, notifications = Maybe.map (\held -> { key = "public-key", devices = held }) devices }


noNotifyOnThePage : Page.Model -> Expectation
noNotifyOnThePage =
    viewing >> Query.findAll [ dataPart "notify" ] >> Query.count (Expect.equal 0)


board : Int -> Maybe (List String) -> Page.Msg
board seq devices =
    TestPage.boardLoaded (boardOf seq devices)


boardChanged : Int -> Maybe (List String) -> Page.Msg
boardChanged seq devices =
    TestPage.boardChanged (boardOf seq devices)


report : Encode.Value -> Page.Msg
report =
    TestPage.pushReportedMsg


found : Maybe { endpoint : String, p256dh : String, auth : String } -> Page.Msg
found subscription =
    Page.TopBarMsg (TopBar.PushFound (Just { blocked = False, endpoint = Maybe.map .endpoint subscription }))


foundBlocked : Page.Msg
foundBlocked =
    Page.TopBarMsg (TopBar.PushFound (Just { blocked = True, endpoint = Nothing }))


turnedOn : Page.Msg
turnedOn =
    Page.TopBarMsg (TopBar.PushTurnedOn device)


turnedOff : Page.Msg
turnedOff =
    Page.TopBarMsg (TopBar.PushTurnedOff device)


{-| Notifications on: the browser and docket hold the same subscription.
-}
onDevice : List Page.Msg
onDevice =
    [ board 1 (Just [ device.endpoint ]), found (Just device) ]


landed : Int -> Int -> Page.Msg
landed n seq =
    TestPage.replyLanded ("page-1:" ++ String.fromInt n) seq


failed : Int -> Page.Msg
failed n =
    TestPage.replyFailed ("page-1:" ++ String.fromInt n)


refused : String -> Page.Msg
refused why =
    TestPage.replyRefused "page-1:1" why


notifyRequest : String -> Int -> Bool -> Requests.Request
notifyRequest page n on =
    { method = "POST"
    , url = "/api/notifications"
    , headers = [ ( "Docket-Page", page ), ( "Docket-Change", "page-1:" ++ String.fromInt n ) ]
    , body =
        Just
            (Encode.object
                [ ( "on", Encode.bool on )
                , ( "subscription"
                  , Encode.object
                        [ ( "endpoint", Encode.string device.endpoint )
                        , ( "keys", Encode.object [ ( "p256dh", Encode.string device.p256dh ), ( "auth", Encode.string device.auth ) ] )
                        ]
                  )
                ]
            )
    , timeout = Just 10000
    }


{-| The page reloaded after the message, finding what its writes added.
-}
reloadAfter : Page.Msg -> Page.Model -> Page.Model
reloadAfter msg model =
    let
        added : List Encode.Value
        added =
            SavedChanges.writes model.sync (apply [ msg ] model).sync
                |> List.filterMap (Decode.decodeValue (Decode.field "add" Decode.value) >> Result.toMaybe)
    in
    Main.init { flags | page = "page-2", unsent = Just (Encode.encode 0 (Encode.list identity added)) }
        |> Tuple.first


{-| A page that restored a report of the saved page.
-}
restored : Page.Model -> Page.Model
restored saved =
    Main.init { flags | page = "page-1", report = Just "r1" }
        |> Tuple.first
        |> apply [ Page.ReportLoaded (Ok { messages = [], scroll = { x = 0, y = 0 }, model = Just saved }) ]


{-| Which of the device's keys the encoded value holds.
-}
keysIn : Encode.Value -> List String
keysIn value =
    List.filter (\key -> String.contains key (Encode.encode 0 value)) [ device.p256dh, device.auth ]


heading : Page.Model -> Query.Single Page.Msg
heading =
    viewing >> Query.find [ dataPiece "masthead" ]


{-| The heading holds one button with this label, which has no key, and a click
on it is the press.
-}
button : String -> Page.Model -> Expectation
button label =
    heading
        >> Expect.all
            [ Query.findAll [ Selector.tag "button" ] >> Query.count (Expect.equal 1)
            , Query.find [ Selector.tag "button" ] >> Query.has [ Selector.exactText label ]
            , Query.findAll [ dataPiece "keycap" ] >> Query.count (Expect.equal 0)
            ]


noButton : Page.Model -> Expectation
noButton =
    heading
        >> Expect.all
            [ Query.findAll [ Selector.tag "button" ] >> Query.count (Expect.equal 0)
            , Query.hasNot [ Selector.text "Notif" ]
            ]


blocked : Page.Model -> Expectation
blocked =
    heading
        >> Expect.all
            [ Query.findAll [ Selector.tag "button" ] >> Query.count (Expect.equal 0)
            , Query.has [ Selector.exactText "Notifications are blocked for docket in this browser" ]
            ]


notBlocked : Page.Model -> Expectation
notBlocked =
    heading >> Query.hasNot [ Selector.text "Notifications are blocked" ]


refusalByButton : Maybe String -> Page.Model -> Expectation
refusalByButton want model =
    case want of
        Just why ->
            heading model
                |> Query.find [ dataPart "refused" ]
                |> Query.has [ Selector.exactText why ]

        Nothing ->
            heading model
                |> Query.findAll [ dataPart "refused" ]
                |> Query.count (Expect.equal 0)


syncLine : Maybe String -> Page.Model -> Expectation
syncLine want model =
    case want of
        Just line ->
            viewing model
                |> Query.find [ dataPiece "sync" ]
                |> Query.has [ Selector.exactText line ]

        Nothing ->
            viewing model
                |> Query.findAll [ dataPiece "sync" ]
                |> Query.count (Expect.equal 0)
