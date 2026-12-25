module NotificationsTest exposing (suite)

{-| Notifications of new asks, driven through the page: the button in the
heading, what is asked of the shell, what the shell reports, and the change
that goes to docket.
-}

import Api
import Board
import Expect exposing (Expectation)
import Fixtures
import Html.Attributes
import Json.Decode as Decode
import Json.Encode as Encode
import Main
import Sync
import Test exposing (Test, describe, test)
import Test.Html.Query as Query
import Test.Html.Selector as Selector exposing (Selector)


suite : Test
suite =
    describe "notifications of new asks"
        [ describe "the button in the heading"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            apply row.msgs Fixtures.fresh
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
                , { name = "is not there on Work, where the threads offer it", msgs = [ board 1 (Just []), found Nothing, Main.TabOpened "work" ], check = noNotifyOnThePage }
                , { name = "is not there on the backlog, where the threads offer it", msgs = [ board 1 (Just []), found Nothing, Main.TabOpened "backlog" ], check = noNotifyOnThePage }
                ]
            )
        , describe "a press asks the shell"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            Main.pushFor (apply row.msgs Fixtures.fresh) Main.NotifyPressed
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
                Main.requestsFor (apply [ board 1 (Just []), found Nothing ] Fixtures.fresh) Main.NotifyPressed
                    |> Expect.equal []
        , describe "what the shell reports is read from its port"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            Decode.decodeString Decode.value row.sent
                                |> Result.map Main.pushReportedMsg
                                |> Expect.equal (Ok row.want)
                )
                [ { name = "at start, with a subscription", sent = """{"found":{"blocked":false,"subscription":""" ++ deviceJson ++ "}}", want = Main.PushFound (Just { blocked = False, endpoint = Just device.endpoint }) }
                , { name = "at start, with none and permission refused", sent = """{"found":{"blocked":true,"subscription":null}}""", want = Main.PushFound (Just { blocked = True, endpoint = Nothing }) }
                , { name = "at start, where web push is unavailable", sent = """{"found":null}""", want = Main.PushFound Nothing }
                , { name = "a subscription made", sent = """{"turnedOn":""" ++ deviceJson ++ "}", want = Main.PushTurnedOn device }
                , { name = "a subscription ended", sent = """{"turnedOff":""" ++ deviceJson ++ "}", want = Main.PushTurnedOff device }
                , { name = "something else, which does nothing", sent = """{"other":1}""", want = Main.NoOp }
                ]
            )
        , describe "once the browser has done its part, the page shows it and tells docket"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            apply row.before Fixtures.fresh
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
                apply [ board 1 (Just []), found Nothing, Main.AnswerPressed "c1" "8080" ] Fixtures.fresh
                    |> Expect.all
                        [ \m -> Main.requestsFor m turnedOn |> Expect.equal []
                        , apply [ turnedOn ]
                            >> (\m -> Main.requestsFor m (landed 1 2))
                            >> Expect.equal [ notifyRequest "page-1" 2 True, Api.boardRequest "page-1" 1 Nothing ]
                        , apply [ turnedOn, landed 1 2, failed 2 ]
                            >> (\m -> Main.requestsFor m Main.RetryTicked)
                            >> Expect.equal [ notifyRequest "page-1" 2 True ]
                        ]
        , describe "a change kept across a reload is shown as not yet sent and sent with its id"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            reloadAfter row.msg (apply row.before Fixtures.fresh)
                                |> Expect.all
                                    [ \m -> Main.requestsFor m Main.Started |> Expect.equal [ notifyRequest "page-2" 1 row.on, Api.boardRequest "page-2" 0 Nothing, Api.backlogRequest "page-2" ]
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
                                    , viewOf >> Query.findAll [ dataPiece "notice" ] >> Query.count (Expect.equal 0)
                                    ]
                )
                [ { name = "as it is refused", page = apply [ board 1 (Just []), found Nothing, turnedOn ] Fixtures.fresh, msgs = [], want = Just "Not applied: no such name" }
                , { name = "through a change of the board", page = apply [ board 1 (Just []), found Nothing, turnedOn ] Fixtures.fresh, msgs = [ boardChanged 2 (Just []) ], want = Just "Not applied: no such name" }
                , { name = "of a change stored before a reload"
                  , page = reloadAfter turnedOn (apply [ board 1 (Just []), found Nothing ] Fixtures.fresh) |> apply [ board 1 (Just []), found (Just device) ]
                  , msgs = []
                  , want = Just "Not applied: no such name"
                  }
                , { name = "of turning them off", page = apply (onDevice ++ [ turnedOff ]) Fixtures.fresh, msgs = [], want = Just "Not applied: no such name" }
                , { name = "until the next change", page = apply [ board 1 (Just []), found Nothing, turnedOn ] Fixtures.fresh, msgs = [ turnedOn, landed 2 2, turnedOff, landed 3 3 ], want = Nothing }
                ]
            )
        , describe "on a page restored from a report, the owner's change discards the saved ones and is sent"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            Main.requestsFor (restored (apply [ board 1 (Just []), found Nothing, turnedOn, failed 1 ] Fixtures.fresh)) row.msg
                                |> Expect.equal [ notifyRequest "page-1" 1 row.on ]
                )
                [ { name = "turning them on", msg = turnedOn, on = True }
                , { name = "turning them off", msg = turnedOff, on = False }
                ]
            )
        , describe "the page's snapshot keeps what the button shows, and neither of the device's keys"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            Main.encodeModel row.page
                                |> Expect.all
                                    [ keysIn >> Expect.equal []
                                    , Decode.decodeValue Main.modelDecoder
                                        >> (\result ->
                                                case result of
                                                    Ok decoded ->
                                                        row.check decoded

                                                    Err error ->
                                                        Expect.fail (Decode.errorToString error)
                                           )
                                    ]
                )
                [ { name = "on", page = apply onDevice Fixtures.fresh, check = button "Notifying this device" }
                , { name = "refused permission", page = apply [ board 1 (Just []), foundBlocked ] Fixtures.fresh, check = blocked }
                , { name = "a change not yet sent", page = apply [ board 1 (Just []), found Nothing, turnedOn ] Fixtures.fresh, check = button "Notifying this device" }
                , { name = "a change docket took that the board does not show yet", page = apply (onDevice ++ [ turnedOff, landed 1 2 ]) Fixtures.fresh, check = button "Notify me" }
                , { name = "a stored change refused before a board", page = reloadAfter turnedOn (apply [ board 1 (Just []), found Nothing ] Fixtures.fresh) |> apply [ refused "no such name" ], check = noButton }
                , { name = "docket's refusal", page = apply [ board 1 (Just []), found Nothing, turnedOn, refused "no such name" ] Fixtures.fresh, check = refusalByButton (Just "Not applied: no such name") }
                ]
            )
        , test "the history keeps a subscription made or ended without its keys" <|
            \_ ->
                apply [ turnedOn, turnedOff ] Fixtures.fresh
                    |> Main.messages
                    |> Expect.equal [ Main.PushTurnedOn { device | p256dh = "", auth = "" }, Main.PushTurnedOff { device | p256dh = "", auth = "" } ]
        ]


device : { endpoint : String, p256dh : String, auth : String }
device =
    { endpoint = "https://push.example/1", p256dh = "device-key", auth = "device-secret" }


{-| The device as the browser's subscription.toJSON() writes it.
-}
deviceJson : String
deviceJson =
    """{"endpoint":"https://push.example/1","expirationTime":null,"keys":{"p256dh":"device-key","auth":"device-secret"}}"""


boardOf : Int -> Maybe (List String) -> Board.Board
boardOf seq devices =
    let
        base : Board.Board
        base =
            Fixtures.board
    in
    { base | seq = seq, notifications = Maybe.map (\held -> { key = "public-key", devices = held }) devices }


noNotifyOnThePage : Main.Model -> Expectation
noNotifyOnThePage =
    viewOf >> Query.findAll [ dataPart "notify" ] >> Query.count (Expect.equal 0)


board : Int -> Maybe (List String) -> Main.Msg
board seq devices =
    Main.BoardLoaded Nothing (Ok (boardOf seq devices))


boardChanged : Int -> Maybe (List String) -> Main.Msg
boardChanged seq devices =
    Main.BoardChanged Nothing (boardOf seq devices)


report : Encode.Value -> Main.Msg
report =
    Main.pushReportedMsg


found : Maybe { endpoint : String, p256dh : String, auth : String } -> Main.Msg
found subscription =
    Main.PushFound (Just { blocked = False, endpoint = Maybe.map .endpoint subscription })


foundBlocked : Main.Msg
foundBlocked =
    Main.PushFound (Just { blocked = True, endpoint = Nothing })


turnedOn : Main.Msg
turnedOn =
    Main.PushTurnedOn device


turnedOff : Main.Msg
turnedOff =
    Main.PushTurnedOff device


{-| Notifications on: the browser and docket hold the same subscription.
-}
onDevice : List Main.Msg
onDevice =
    [ board 1 (Just [ device.endpoint ]), found (Just device) ]


landed : Int -> Int -> Main.Msg
landed n seq =
    Main.ChangeReplied ("page-1:" ++ String.fromInt n) (Sync.Landed seq)


failed : Int -> Main.Msg
failed n =
    Main.ChangeReplied ("page-1:" ++ String.fromInt n) Sync.Failed


refused : String -> Main.Msg
refused why =
    Main.ChangeReplied "page-1:1" (Sync.Refused why)


notifyRequest : String -> Int -> Bool -> Api.Request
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


apply : List Main.Msg -> Main.Model -> Main.Model
apply msgs model =
    List.foldl (\msg m -> Main.update msg m |> Tuple.first) model msgs


{-| The page reloaded after the message, finding what its writes added.
-}
reloadAfter : Main.Msg -> Main.Model -> Main.Model
reloadAfter msg model =
    let
        added : List Encode.Value
        added =
            Sync.writes model.sync (apply [ msg ] model).sync
                |> List.filterMap (Decode.decodeValue (Decode.field "add" Decode.value) >> Result.toMaybe)
    in
    Main.init { page = "page-2", pageBuild = "build-1", pageCommit = "abc123", report = Nothing, view = "board", unsent = Just (Encode.encode 0 (Encode.list identity added)), touch = False, connection = Fixtures.connection }
        |> Tuple.first


{-| A page that restored a report of the saved page.
-}
restored : Main.Model -> Main.Model
restored saved =
    Main.init { page = "page-1", pageBuild = "build-1", pageCommit = "abc123", report = Just "r1", view = "board", unsent = Nothing, touch = False, connection = Fixtures.connection }
        |> Tuple.first
        |> apply [ Main.ReportLoaded (Ok { messages = [], scroll = { x = 0, y = 0 }, model = Just saved }) ]


{-| Which of the device's keys the encoded value holds.
-}
keysIn : Encode.Value -> List String
keysIn value =
    List.filter (\key -> String.contains key (Encode.encode 0 value)) [ device.p256dh, device.auth ]


viewOf : Main.Model -> Query.Single Main.Msg
viewOf model =
    Main.view model |> Query.fromHtml


heading : Main.Model -> Query.Single Main.Msg
heading =
    viewOf >> Query.find [ dataPiece "masthead" ]


{-| The heading holds one button with this label, which has no key, and a click
on it is the press.
-}
button : String -> Main.Model -> Expectation
button label =
    heading
        >> Expect.all
            [ Query.findAll [ Selector.tag "button" ] >> Query.count (Expect.equal 1)
            , Query.find [ Selector.tag "button" ] >> Query.has [ Selector.exactText label ]
            , Query.findAll [ dataPiece "keycap" ] >> Query.count (Expect.equal 0)
            ]


noButton : Main.Model -> Expectation
noButton =
    heading
        >> Expect.all
            [ Query.findAll [ Selector.tag "button" ] >> Query.count (Expect.equal 0)
            , Query.hasNot [ Selector.text "Notif" ]
            ]


blocked : Main.Model -> Expectation
blocked =
    heading
        >> Expect.all
            [ Query.findAll [ Selector.tag "button" ] >> Query.count (Expect.equal 0)
            , Query.has [ Selector.exactText "Notifications are blocked for docket in this browser" ]
            ]


notBlocked : Main.Model -> Expectation
notBlocked =
    heading >> Query.hasNot [ Selector.text "Notifications are blocked" ]


refusalByButton : Maybe String -> Main.Model -> Expectation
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


syncLine : Maybe String -> Main.Model -> Expectation
syncLine want model =
    case want of
        Just line ->
            viewOf model
                |> Query.find [ dataPiece "sync" ]
                |> Query.has [ Selector.exactText line ]

        Nothing ->
            viewOf model
                |> Query.findAll [ dataPiece "sync" ]
                |> Query.count (Expect.equal 0)


dataPiece : String -> Selector
dataPiece name =
    Selector.attribute (Html.Attributes.attribute "data-piece" name)


dataPart : String -> Selector
dataPart name =
    Selector.attribute (Html.Attributes.attribute "data-part" name)
