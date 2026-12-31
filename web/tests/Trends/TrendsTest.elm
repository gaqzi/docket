module Trends.TrendsTest exposing (openedAt, showing, suite)

{-| The Trends section: its link in the bar, when it reads GET /api/trends, the
charts it draws of a reply, what a dot says and opens, the day shown and the
ways to others, and a report of it.
-}

import Connection.Effect as Effect
import Dict
import Expect exposing (Expectation)
import Html.Attributes
import Http
import Json.Decode as Decode
import Json.Encode as Encode
import Main
import Page.Page as Page
import Page.PageView as PageView
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (Selector, attribute, containing, exactText, style, tag, text)
import TestPage exposing (apply, flags, viewing)
import TestQuery exposing (dataPart, dataPiece)
import Trends.Amount as Amount
import Trends.TrendsSection as TrendsSection


suite : Test
suite =
    describe "the Trends section"
        [ bar
        , reads
        , charts
        , scales
        , amounts
        , dots
        , taps
        , saved
        , picker
        , addresses
        , verdicts
        , shownDays
        ]



-- PICKING A PROJECT


{-| The reply for a project with no story of the days shown.
-}
withoutStories : String -> Encode.Value
withoutStories project =
    Encode.object
        [ ( "project", Encode.string project )
        , ( "projects", Encode.list Encode.string [ "alpha" ] )
        , ( "days", Encode.list identity [] )
        , ( "metrics", Encode.list identity [] )
        , ( "stories", Encode.list identity [] )
        ]


select : Page.Model -> Query.Single Page.Msg
select model =
    section model |> Query.find [ tag "select" ]


{-| The message of picking the project in the select.
-}
picking : String -> Page.Model -> Page.Msg
picking project model =
    select model
        |> Event.simulate (Event.input project)
        |> Event.toResult
        |> Result.withDefault Page.NoOp


picker : Test
picker =
    describe "the project picker"
        [ test "holds the projects with a story by name, with the one shown picked" <|
            \_ ->
                select (showing twoDays)
                    |> Expect.all
                        [ Query.has [ attribute (Html.Attributes.value "alpha") ]
                        , Query.findAll [ tag "option" ]
                            >> Expect.all
                                [ Query.count (Expect.equal 2)
                                , Query.index 0 >> Query.has [ exactText "alpha" ]
                                , Query.index 1 >> Query.has [ exactText "beta" ]
                                ]
                        ]
        , test "picking one reads it" <|
            \_ ->
                asked (showing twoDays) (picking "beta" (showing twoDays))
                    |> Expect.equal [ "/api/trends?project=beta" ]
        , test "after a pick whose read failed it stays on the project of the charts, and the picked one is read again" <|
            \_ ->
                let
                    before : Page.Model
                    before =
                        showing twoDays

                    pick : Page.Msg
                    pick =
                        picking "beta" before
                in
                apply [ pick, replyTo before pick Http.NetworkError_ ] before
                    |> Expect.all
                        [ select >> Query.has [ attribute (Html.Attributes.value "alpha") ]
                        , \model -> asked model tick |> Expect.equal [ "/api/trends?project=beta" ]
                        ]
        , test "a project docket knows no story of has its name picked, the page says so, and another can be picked" <|
            \_ ->
                showing (withoutStories "gone")
                    |> Expect.all
                        [ section >> Query.has [ text "No finished stories of gone yet" ]
                        , section >> none "legend"
                        , select >> Query.has [ attribute (Html.Attributes.value "gone") ]
                        , select
                            >> Query.findAll [ tag "option" ]
                            >> Expect.all
                                [ Query.count (Expect.equal 2)
                                , Query.index 0 >> Query.has [ exactText "gone", attribute (Html.Attributes.disabled True) ]
                                , Query.index 1 >> Query.has [ exactText "alpha" ]
                                ]
                        ]
        ]


addresses : Test
addresses =
    describe "the project of the address"
        [ test "a page opened at an address naming one reads it" <|
            \_ ->
                asked (Main.init { flags | view = "trends", project = Just "beta" } |> Tuple.first) Page.Started
                    |> Expect.equal [ "/api/trends?project=beta" ]
        , test "going back to an address naming one reads it" <|
            \_ ->
                asked (showing twoDays) (Page.TrendsOpened { project = Just "beta", day = Nothing })
                    |> Expect.equal [ "/api/trends?project=beta" ]
        , test "a name with a character the query gives a meaning of its own is read as one name" <|
            \_ ->
                asked (Main.init { flags | view = "trends", project = Just "a&b" } |> Tuple.first) Page.Started
                    |> Expect.equal [ "/api/trends?project=a%26b" ]
        , test "going back to the plain address names none" <|
            \_ ->
                asked (showing twoDays) (Page.TrendsOpened { project = Nothing, day = Nothing })
                    |> Expect.equal [ "/api/trends" ]
        ]



-- THE PAGE AT TRENDS


toTrends : Page.Msg
toTrends =
    Page.TabOpened "trends"


tick : Page.Msg
tick =
    Page.TrendsSectionMsg TrendsSection.TrendsTick


onTrends : Page.Model
onTrends =
    apply [ toTrends ] TestPage.fresh


{-| The addresses asked for by the message.
-}
asked : Page.Model -> Page.Msg -> List String
asked model msg =
    Main.requestsFor model msg
        |> List.map .url
        |> List.filter (String.startsWith "/api/trends")


{-| The reply docket gives to the read the message asks for, as the message it
comes back as.
-}
replyTo : Page.Model -> Page.Msg -> Http.Response String -> Page.Msg
replyTo model msg response =
    Main.effectsOf model msg
        |> List.filterMap
            (\effect ->
                case effect of
                    Effect.Ask request read ->
                        if String.startsWith "/api/trends" request.url then
                            Just (read response)

                        else
                            Nothing

                    _ ->
                        Nothing
            )
        |> List.head
        |> Maybe.withDefault Page.NoOp


good : Encode.Value -> Http.Response String
good value =
    Http.GoodStatus_ { url = "/api/trends", statusCode = 200, statusText = "OK", headers = Dict.empty } (Encode.encode 0 value)


{-| The page on Trends, answered with the reply.
-}
showing : Encode.Value -> Page.Model
showing value =
    apply [ toTrends, replyTo TestPage.fresh toTrends (good value) ] TestPage.fresh



-- REPLIES


type alias Story =
    { id : String
    , day : String
    , time : String
    , values : List (Maybe Float)
    }


type Day
    = Without
    | One Float
    | Many { typical : Float, middle : ( Float, Float ), most : ( Float, Float ) }


reply : { days : List String, metrics : List ( String, String, List Day ), stories : List Story } -> Encode.Value
reply =
    replyWith []


{-| As reply, with further fields.
-}
replyWith : List ( String, Encode.Value ) -> { days : List String, metrics : List ( String, String, List Day ), stories : List Story } -> Encode.Value
replyWith more shown =
    [ ( "project", Encode.string "alpha" )
    , ( "folder", Encode.string "/w/alpha" )
    , ( "projects", Encode.list Encode.string [ "alpha", "beta" ] )
    , ( "days", Encode.list Encode.string shown.days )
    , ( "metrics"
      , Encode.list
            (\( name, unit, days ) ->
                Encode.object [ ( "name", Encode.string name ), ( "unit", Encode.string unit ), ( "days", Encode.list day days ) ]
            )
            shown.metrics
      )
    , ( "stories", Encode.list story shown.stories )
    ]
        |> (\fields -> Encode.object (fields ++ more))


day : Day -> Encode.Value
day spread =
    let
        range : ( Float, Float ) -> Encode.Value
        range ( from, to ) =
            Encode.object [ ( "from", Encode.float from ), ( "to", Encode.float to ) ]
    in
    case spread of
        Without ->
            Encode.null

        One typical ->
            Encode.object [ ( "typical", Encode.float typical ) ]

        Many many ->
            Encode.object [ ( "typical", Encode.float many.typical ), ( "middle", range many.middle ), ( "most", range many.most ) ]


story : Story -> Encode.Value
story one =
    Encode.object
        [ ( "id", Encode.string one.id )
        , ( "title", Encode.string ("Title of " ++ one.id) )
        , ( "day", Encode.string one.day )
        , ( "time", Encode.string one.time )
        , ( "values", Encode.list (Maybe.map Encode.float >> Maybe.withDefault Encode.null) one.values )
        ]


{-| A reply of one metric, working time, on one day with stories of those
minutes, at noon.
-}
minutes : List Float -> Encode.Value
minutes values =
    reply
        { days = [ "2026-03-02" ]
        , metrics = [ ( "Working time", "minutes", [ Maybe.withDefault Without (Maybe.map One (List.head values)) ] ) ]
        , stories = List.indexedMap (\i v -> Story ("al-" ++ String.fromInt (i + 1)) "2026-03-02" "12:00" [ Just v ]) values
        }


{-| Two days, the first without a story, and two metrics, the second without a
value. al-1's and al-2's values are whole powers of ten, at whose heights the
chart's lines are known.
-}
twoDays : Encode.Value
twoDays =
    reply
        { days = [ "2026-03-01", "2026-03-02" ]
        , metrics =
            [ ( "Working time", "minutes", [ Without, Many { typical = 100, middle = ( 10, 1000 ), most = ( 10, 100 ) } ] )
            , ( "Delivery time", "minutes", [ Without, Without ] )
            ]
        , stories =
            [ Story "al-1" "2026-03-02" "00:00" [ Just 10, Nothing ]
            , Story "al-2" "2026-03-02" "18:00" [ Just 1000, Nothing ]
            ]
        }



-- QUERIES


section : Page.Model -> Query.Single Page.Msg
section model =
    viewing model |> Query.find [ dataPiece "trends" ]


chartOf : Int -> Page.Model -> Query.Single Page.Msg
chartOf index model =
    section model |> Query.findAll [ dataPart "metric" ] |> Query.index index


at : String -> String -> Selector
at name value =
    attribute (Html.Attributes.attribute name value)


{-| The texts of the elements of the part, in order, are these.
-}
reads_ : String -> List String -> Query.Single msg -> Expectation
reads_ part texts query =
    query
        |> Query.findAll [ dataPart part ]
        |> Expect.all
            (Query.count (Expect.equal (List.length texts))
                :: List.indexedMap (\i shown -> Query.index i >> Query.has [ exactText shown ]) texts
            )


only : String -> List Selector -> Query.Single msg -> Expectation
only part selectors query =
    query
        |> Query.findAll [ dataPart part ]
        |> Expect.all [ Query.count (Expect.equal 1), Query.first >> Query.has selectors ]


none : String -> Query.Single msg -> Expectation
none part query =
    query |> Query.findAll [ dataPart part ] |> Query.count (Expect.equal 0)



-- TESTS


bar : Test
bar =
    describe "the bar"
        [ test "has a link Trends after Feed, without a count, that opens /trends" <|
            \_ ->
                viewing TestPage.fresh
                    |> Query.find [ dataPiece "tabs" ]
                    |> Query.children [ tag "a" ]
                    |> Expect.all
                        [ Query.count (Expect.equal 5)
                        , Query.index 4 >> Query.has [ attribute (Html.Attributes.href "/trends"), exactText "Trends" ]
                        ]
        ]


reads : Test
reads =
    describe "reading GET /api/trends"
        [ test "opening the section reads it, naming no project" <|
            \_ ->
                asked TestPage.fresh toTrends
                    |> Expect.equal [ "/api/trends" ]
        , test "a page opened at /trends reads it" <|
            \_ ->
                asked (Main.init { flags | view = "trends" } |> Tuple.first) Page.Started
                    |> Expect.equal [ "/api/trends" ]
        , test "it is read every 60 seconds" <|
            \_ ->
                Main.ticks
                    |> List.filter (Tuple.second >> (==) tick)
                    |> List.map Tuple.first
                    |> Expect.equal [ 60000 ]
        , test "a tick reads nothing while another section is shown" <|
            \_ ->
                asked (apply [ toTrends, Page.TabOpened "board" ] TestPage.fresh) tick
                    |> Expect.equal []
        , test "a later read names the project shown" <|
            \_ ->
                asked (showing twoDays) tick
                    |> Expect.equal [ "/api/trends?project=alpha" ]
        , test "opening the section again names no project" <|
            \_ ->
                asked (apply [ Page.TabOpened "board" ] (showing twoDays)) toTrends
                    |> Expect.equal [ "/api/trends" ]
        , test "a reply to a read of an earlier opening is not taken" <|
            \_ ->
                apply [ toTrends, toTrends, replyTo TestPage.fresh toTrends (good twoDays) ] TestPage.fresh
                    |> asked
                    |> (\ask -> ask tick)
                    |> Expect.equal [ "/api/trends" ]
        , test "a failed read keeps the charts" <|
            \_ ->
                let
                    model : Page.Model
                    model =
                        showing twoDays
                in
                apply [ replyTo model tick Http.NetworkError_ ] model
                    |> section
                    |> Expect.all
                        [ Query.findAll [ dataPart "metric" ] >> Query.count (Expect.equal 2)
                        , Query.findAll [ dataPart "dot" ] >> Query.count (Expect.equal 2)
                        ]
        , test "with no story the page says so, and has no chart" <|
            \_ ->
                showing
                    (Encode.object [ ( "projects", Encode.list identity [] ), ( "days", Encode.list identity [] ), ( "metrics", Encode.list identity [] ), ( "stories", Encode.list identity [] ) ])
                    |> section
                    |> Expect.all
                        [ Query.has [ text "No finished stories yet" ]
                        , none "metric"
                        , none "legend"
                        ]
        , test "before the first reply the section holds nothing" <|
            \_ ->
                section onTrends
                    |> Query.hasNot [ text "No finished stories yet" ]
        ]


charts : Test
charts =
    describe "the charts of a reply"
        [ test "a line over them says what is drawn" <|
            \_ ->
                section (showing twoDays)
                    |> only "legend" [ exactText "A dot is one story. The thick line is the typical one of the day, the box the middle half, the thin line all but the top and bottom tenth. Orange: over twice the typical story." ]
        , test "one for each metric, under its name, with a column for each day under its date" <|
            \_ ->
                section (showing twoDays)
                    |> Expect.all
                        [ Query.findAll [ tag "h3" ]
                            >> Expect.all
                                [ Query.count (Expect.equal 2)
                                , Query.index 0 >> Query.has [ exactText "Working time" ]
                                , Query.index 1 >> Query.has [ exactText "Delivery time" ]
                                ]
                        , Query.findAll [ dataPart "metric" ]
                            >> Query.each (Expect.all [ reads_ "date" [ "1", "2" ], reads_ "month" [ "Mar", "Mar" ] ])
                        ]
        , test "a day's box, thin line and typical line with its number; nothing in a day without" <|
            \_ ->
                chartOf 0 (showing twoDays)
                    |> Expect.all
                        [ only "box" [ at "y" "16", at "height" "244" ]
                        , only "wick" [ at "y1" "260", at "y2" "138" ]
                        , only "typical" [ at "y1" "138", at "y2" "138" ]
                        , reads_ "value" [ "100 min" ]
                        ]
        , test "a day with one story has its typical line and number, and no box or thin line" <|
            \_ ->
                chartOf 0 (showing (minutes [ 43 ]))
                    |> Expect.all
                        [ none "box"
                        , none "wick"
                        , reads_ "value" [ "43 min" ]
                        ]
        , test "a chart without a value has its title and columns, and no line of a scale" <|
            \_ ->
                chartOf 1 (showing twoDays)
                    |> Expect.all
                        [ reads_ "date" [ "1", "2" ]
                        , reads_ "tick" []
                        , none "dot"
                        ]
        , test "a dot for each story that has the metric, across its column by the time it closed" <|
            \_ ->
                chartOf 0 (showing twoDays)
                    |> Query.findAll [ dataPart "dot" ]
                    |> Expect.all
                        [ Query.count (Expect.equal 2)
                        , Query.index 0 >> Query.has [ at "cx" "352.8", at "cy" "260" ]
                        , Query.index 1 >> Query.has [ at "cx" "513.6", at "cy" "16" ]
                        ]
        ]


scales : Test
scales =
    describe "the lines of a chart's scale"
        (List.map
            (\row ->
                test row.name <|
                    \_ ->
                        chartOf 0 (showing (minutes row.values))
                            |> reads_ "tick" row.lines
            )
            [ { name = "at 1, 2 and 5 times powers of ten, from one at or below the lowest to one at or above the highest"
              , values = [ 3, 30 ]
              , lines = [ "2 min", "5 min", "10 min", "20 min", "50 min" ]
              }
            , { name = "from and to a value on a line", values = [ 10, 20 ], lines = [ "10 min", "20 min" ] }
            , { name = "two when all are one value on a line", values = [ 10, 10 ], lines = [ "10 min", "20 min" ] }
            , { name = "0 left out of the ends", values = [ 0, 30, 40 ], lines = [ "20 min", "50 min" ] }
            , { name = "1 and 2 with only zeros", values = [ 0 ], lines = [ "1 min", "2 min" ] }
            ]
            ++ [ test "a value of 0 is drawn on the bottom line" <|
                    \_ ->
                        chartOf 0 (showing (minutes [ 0, 30 ]))
                            |> Query.findAll [ dataPart "dot" ]
                            |> Query.index 0
                            |> Query.has [ at "cy" "260" ]
               ]
        )


amounts : Test
amounts =
    describe "a number as the section writes it"
        (List.map
            (\( unit, value, written ) ->
                test (unit ++ " " ++ String.fromFloat value ++ " as " ++ written) <|
                    \_ ->
                        Amount.amount unit value
                            |> Expect.equal written
            )
            [ ( "minutes", 43.4, "43 min" )
            , ( "minutes", 599, "599 min" )
            , ( "minutes", 600, "10 h" )
            , ( "minutes", 1380, "23 h" )
            , ( "tokens", 999, "999" )
            , ( "tokens", 1000, "1k" )
            , ( "tokens", 850400, "850k" )
            , ( "tokens", 1000000, "1.0M" )
            , ( "tokens", 8449000, "8.4M" )
            , ( "tokens", 13000000, "13.0M" )
            , ( "tokens", 100000000, "100M" )
            , ( "tokens", 132400000, "132M" )
            , ( "tokens", 1200000000, "1.2B" )
            , ( "tokens", 999.6, "1k" )
            , ( "tokens", 999600, "1.0M" )
            , ( "tokens", 99960000, "100M" )
            , ( "tokens", 999600000, "1.0B" )
            ]
        )


{-| al-1, closed on 2 March at 14:30, with no main session.
-}
al1 : Encode.Value
al1 =
    reply
        { days = [ "2026-03-02" ]
        , metrics =
            [ ( "Working time", "minutes", [ One 43 ] )
            , ( "Agents' tokens", "tokens", [ One 9400000 ] )
            , ( "Main session's tokens", "tokens", [ Without ] )
            , ( "Delivery time", "minutes", [ One 60 ] )
            ]
        , stories = [ Story "al-1" "2026-03-02" "14:30" [ Just 43, Just 9400000, Nothing, Just 60 ] ]
        }


dotOf : Page.Model -> Query.Single Page.Msg
dotOf model =
    chartOf 0 model |> Query.find [ dataPart "dot" ]


{-| The page after the event on al-1's dot in the chart of working time.
-}
after : ( String, Encode.Value ) -> Page.Model -> Page.Model
after event model =
    dotOf model
        |> Event.simulate event
        |> Event.toResult
        |> Result.map (\msg -> apply [ msg ] model)
        |> Result.withDefault model


detail : List String
detail =
    [ "al-1", "Title of al-1", "Working time 43 min", "Agents' tokens 9.4M", "Delivery time 60 min", "2 March 14:30" ]


dots : Test
dots =
    describe "a story's dot"
        (List.map
            (\( name, event ) ->
                test ("shows its story when " ++ name) <|
                    \_ ->
                        after event (showing al1)
                            |> chartOf 0
                            |> Query.find [ dataPart "detail" ]
                            |> Query.children []
                            |> Expect.all
                                (Query.count (Expect.equal 6)
                                    :: List.indexedMap (\i line -> Query.index i >> Query.has [ exactText line ]) detail
                                )
            )
            [ ( "it has the focus", Event.focus ), ( "the pointer is on it", Event.mouseEnter ) ]
            ++ List.map
                (\( name, come, go ) ->
                    test ("no longer shows it when " ++ name) <|
                        \_ ->
                            showing al1
                                |> after come
                                |> after go
                                |> section
                                |> none "detail"
                )
                [ ( "the focus leaves it", Event.focus, Event.blur ), ( "the pointer leaves it", Event.mouseEnter, Event.mouseLeave ) ]
            ++ List.map
                (\( name, event ) ->
                    test ("opens the story's bead when " ++ name) <|
                        \_ ->
                            dotOf (showing al1)
                                |> Event.simulate event
                                |> Event.toResult
                                |> Result.map (Main.requestsFor (showing al1) >> List.map .url)
                                |> Expect.equal (Ok [ "/api/beads/al-1?project=%2Fw%2Falpha" ])
                )
                [ ( "pressed", Event.click )
                , ( "Enter is pressed on it", keyDown "Enter" )
                , ( "Space is pressed on it", keyDown " " )
                ]
            ++ [ test "takes no other key" <|
                    \_ ->
                        dotOf (showing al1)
                            |> Event.simulate (keyDown "Tab")
                            |> Event.toResult
                            |> Expect.err
               , test "of the last column has its story's box stand from the chart's right edge, inside the page" <|
                    \_ ->
                        chartOf 0 (showing twoDays)
                            |> Query.findAll [ dataPart "dot" ]
                            |> Query.index 1
                            |> Event.simulate Event.focus
                            |> Event.toResult
                            |> Result.map (\msg -> apply [ msg ] (showing twoDays))
                            |> Result.map (chartOf 0 >> Query.find [ dataPart "detail" ] >> Query.has [ style "right" "14.4%" ])
                            |> Result.withDefault (Expect.fail "the dot takes no focus")
               , test "can be reached by the keys" <|
                    \_ ->
                        dotOf (showing al1)
                            |> Query.has [ at "tabindex" "0", at "role" "button" ]
               ]
        )


taps : Test
taps =
    let
        held : Page.Model
        held =
            apply [ toTrends, replyTo TestPage.phone toTrends (good al1) ] TestPage.phone

        tapped : Page.Model -> Result String (List String)
        tapped model =
            dotOf model
                |> Event.simulate Event.click
                |> Event.toResult
                |> Result.map (Main.requestsFor model >> List.map .url)

        bead : Result String (List String)
        bead =
            Ok [ "/api/beads/al-1?project=%2Fw%2Falpha" ]
    in
    describe "a story's dot on a touch screen"
        [ test "shows its story on the first tap, and opens nothing" <|
            \_ ->
                Expect.all
                    [ \_ -> tapped held |> Expect.equal (Ok [])
                    , \_ -> held |> after Event.click |> chartOf 0 |> Query.has [ dataPart "detail" ]
                    ]
                    ()
        , test "opens the bead on the second tap" <|
            \_ ->
                held |> after Event.focus |> after Event.click |> tapped |> Expect.equal bead
        , test "shows its story when the focus comes before the tap, as a browser sends them" <|
            \_ ->
                held |> after Event.focus |> tapped |> Expect.equal (Ok [])
        , test "tapped after another one, shows its own story and opens nothing" <|
            \_ ->
                let
                    other : Page.Model -> Query.Single Page.Msg
                    other model =
                        chartOf 1 model |> Query.find [ dataPart "dot" ]

                    first : Page.Model
                    first =
                        held |> after Event.click

                    second : Result String Page.Msg
                    second =
                        other first |> Event.simulate Event.click |> Event.toResult
                in
                Expect.all
                    [ \_ -> second |> Result.map (Main.requestsFor first >> List.map .url) |> Expect.equal (Ok [])
                    , \_ ->
                        second
                            |> Result.map (\msg -> apply [ msg ] first |> chartOf 1 |> Query.has [ dataPart "detail" ])
                            |> Result.withDefault (Expect.fail "the other dot takes no click")
                    ]
                    ()
        , test "shows its story first again once the focus has left it" <|
            \_ ->
                held |> after Event.click |> after Event.blur |> tapped |> Expect.equal (Ok [])
        , test "takes no notice of the mouse events a browser makes up for a tap" <|
            \_ ->
                dotOf held |> Event.simulate Event.mouseEnter |> Event.toResult |> Expect.err
        , test "opens the bead at once on Enter" <|
            \_ ->
                dotOf held
                    |> Event.simulate (keyDown "Enter")
                    |> Event.toResult
                    |> Result.map (Main.requestsFor held >> List.map .url)
                    |> Expect.equal bead
        ]


keyDown : String -> ( String, Encode.Value )
keyDown key =
    Event.custom "keydown" (Encode.object [ ( "key", Encode.string key ) ])


saved : Test
saved =
    test "a report's saved page shows the charts it had" <|
        \_ ->
            showing twoDays
                |> Page.encodeModel
                |> Decode.decodeValue Page.modelDecoder
                |> Result.map (PageView.view >> Query.fromHtml >> Query.findAll [ dataPart "metric" ] >> Query.count (Expect.equal 2))
                |> Result.mapError Decode.errorToString
                |> (\result ->
                        case result of
                            Ok expectation ->
                                expectation

                            Err error ->
                                Expect.fail error
                   )



-- THE DAY SHOWN


{-| twoDays as the reply for the day, with what leads from it.
-}
onDayReply : List ( String, Encode.Value ) -> Encode.Value
onDayReply fields =
    replyWith fields { days = [ "2026-03-02" ], metrics = [], stories = [] }


theDay : String -> String -> List ( String, Encode.Value ) -> Encode.Value
theDay date relative more =
    onDayReply (( "day", Encode.string date ) :: ( "relative", Encode.string relative ) :: more)


{-| The page at Trends opened at the day, answered with the reply.
-}
openedAt : Maybe String -> String -> Encode.Value -> Page.Model
openedAt project date value =
    let
        open : Page.Msg
        open =
            Page.TrendsOpened { project = project, day = Just date }
    in
    apply [ open, replyTo TestPage.fresh open (good value) ] TestPage.fresh


button : String -> Page.Model -> Query.Single Page.Msg
button name model =
    section model |> Query.find [ tag "button", attribute (Html.Attributes.attribute "aria-label" name) ]


{-| The addresses read after a press of the button.
-}
pressing : String -> Page.Model -> List String
pressing name model =
    button name model
        |> Event.simulate Event.click
        |> Event.toResult
        |> Result.map (asked model)
        |> Result.withDefault []


refused : Http.Response String
refused =
    Http.BadStatus_ { url = "/api/trends", statusCode = 400, statusText = "Bad Request", headers = Dict.empty } """{"error":"there is no such day to show"}"""


{-| The page at Trends at a day docket refuses.
-}
atNoDay : Page.Model
atNoDay =
    let
        open : Page.Msg
        open =
            Page.TrendsOpened { project = Just "alpha", day = Just "soon" }
    in
    apply [ open, replyTo TestPage.fresh open refused ] TestPage.fresh


shownDays : Test
shownDays =
    describe "the day shown"
        [ test "a page opened at an address with a day reads that day" <|
            \_ ->
                asked (Main.init { flags | view = "trends", project = Just "beta", day = Just "2026-03-02" } |> Tuple.first) Page.Started
                    |> Expect.equal [ "/api/trends?project=beta&day=2026-03-02" ]
        , test "a later read names the day of the address" <|
            \_ ->
                asked (openedAt Nothing "now" (theDay "2026-03-05" "today" [])) tick
                    |> Expect.equal [ "/api/trends?project=alpha&day=now" ]
        , test "the bar's link reads no day" <|
            \_ ->
                asked (openedAt (Just "alpha") "now" (theDay "2026-03-05" "today" [])) toTrends
                    |> Expect.equal [ "/api/trends" ]
        , test "a tick on yesterday asks for no day, so that it stays yesterday after midnight" <|
            \_ ->
                asked (showing (theDay "2026-03-04" "yesterday" [])) tick
                    |> Expect.equal [ "/api/trends?project=alpha" ]
        , test "a refused day that a later read answers is shown" <|
            \_ ->
                apply [ tick, replyTo atNoDay tick (good (theDay "2026-03-04" "yesterday" [])) ] atNoDay
                    |> section
                    |> Expect.all
                        [ only "day" [ exactText "Yesterday, 4 March" ]
                        , Query.hasNot [ text "There is no such day to show" ]
                        ]
        , test "today is so named" <|
            \_ ->
                openedAt Nothing "now" (theDay "2026-03-05" "today" [])
                    |> section
                    |> only "day" [ exactText "Today so far, 5 March" ]
        , test "yesterday is so named" <|
            \_ ->
                openedAt Nothing "2026-03-04" (theDay "2026-03-04" "yesterday" [])
                    |> section
                    |> only "day" [ exactText "Yesterday, 4 March" ]
        , test "another day is its date" <|
            \_ ->
                showing (onDayReply [ ( "day", Encode.string "2026-03-02" ) ])
                    |> section
                    |> only "day" [ exactText "2 March" ]
        , test "a day whose last costs are not logged yet says so" <|
            \_ ->
                showing (theDay "2026-03-04" "yesterday" [ ( "partial", Encode.bool True ) ])
                    |> section
                    |> only "missing" [ exactText "A cost is logged an hour or more after its story closed, so the last hour or two are missing." ]
        , test "a day with all its costs says nothing of them" <|
            \_ ->
                showing (theDay "2026-03-04" "yesterday" [])
                    |> section
                    |> none "missing"
        , test "the button for the day before reads it, naming the project shown" <|
            \_ ->
                showing (theDay "2026-03-04" "yesterday" [ ( "before", Encode.string "2026-03-03" ) ])
                    |> pressing "The day before"
                    |> Expect.equal [ "/api/trends?project=alpha&day=2026-03-03" ]
        , test "the button for the day after leads to yesterday without a date" <|
            \_ ->
                openedAt (Just "alpha") "2026-03-03" (theDay "2026-03-03" "" [ ( "after", Encode.string "" ) ])
                    |> pressing "The day after"
                    |> Expect.equal [ "/api/trends?project=alpha" ]
        , test "Now reads today" <|
            \_ ->
                showing (theDay "2026-03-04" "yesterday" [])
                    |> pressing "Now"
                    |> Expect.equal [ "/api/trends?project=alpha&day=now" ]
        , test "without a day before or after their buttons are off, and on today so is Now" <|
            \_ ->
                openedAt Nothing "now" (theDay "2026-03-05" "today" [])
                    |> Expect.all
                        (List.map (\name -> button name >> Query.has [ attribute (Html.Attributes.disabled True) ])
                            [ "The day before", "The day after", "Now" ]
                        )
        , test "picking a project keeps the day" <|
            \_ ->
                let
                    model : Page.Model
                    model =
                        openedAt (Just "alpha") "2026-03-02" (theDay "2026-03-02" "" [])
                in
                asked model (picking "beta" model)
                    |> Expect.equal [ "/api/trends?project=beta&day=2026-03-02" ]
        , test "a project with stories, but none by the day, has none by it" <|
            \_ ->
                showing
                    (Encode.object
                        [ ( "project", Encode.string "alpha" )
                        , ( "projects", Encode.list Encode.string [ "alpha" ] )
                        , ( "day", Encode.string "2026-02-27" )
                        , ( "days", Encode.list identity [] )
                        , ( "metrics", Encode.list identity [] )
                        , ( "stories", Encode.list identity [] )
                        ]
                    )
                    |> section
                    |> Query.has [ text "No finished stories of alpha by 27 February" ]
        , test "with no project that has a story by the day, there are none by it" <|
            \_ ->
                showing
                    (Encode.object
                        [ ( "projects", Encode.list Encode.string [ "alpha" ] )
                        , ( "day", Encode.string "2026-02-27" )
                        , ( "days", Encode.list identity [] )
                        , ( "metrics", Encode.list identity [] )
                        , ( "stories", Encode.list identity [] )
                        ]
                    )
                    |> section
                    |> Query.has [ text "No finished stories by 27 February" ]
        , test "a failed read keeps what is shown, under its day" <|
            \_ ->
                let
                    before : Page.Model
                    before =
                        openedAt (Just "alpha") "2026-03-02" (theDay "2026-03-02" "" [ ( "before", Encode.string "2026-03-01" ) ])

                    press : Page.Msg
                    press =
                        button "The day before" before
                            |> Event.simulate Event.click
                            |> Event.toResult
                            |> Result.withDefault Page.NoOp
                in
                apply [ press, replyTo before press Http.NetworkError_ ] before
                    |> section
                    |> only "day" [ exactText "2 March" ]
        , test "a day docket refuses is said not to be there, and nothing else is shown" <|
            \_ ->
                atNoDay
                    |> section
                    |> Expect.all
                        [ Query.has [ text "There is no such day to show" ]
                        , Query.findAll [ tag "button" ] >> Query.count (Expect.equal 2)
                        , none "metric"
                        ]
        , test "from a refused day Yesterday reads yesterday" <|
            \_ ->
                pressing "Yesterday" atNoDay
                    |> Expect.equal [ "/api/trends?project=alpha" ]
        , test "from a refused day Now reads today" <|
            \_ ->
                pressing "Now" atNoDay
                    |> Expect.equal [ "/api/trends?project=alpha&day=now" ]
        , test "leaving a refused day drops what was said of it" <|
            \_ ->
                apply [ toTrends ] atNoDay
                    |> section
                    |> Query.hasNot [ text "There is no such day to show" ]
        , test "a report's saved page of a refused day says so" <|
            \_ ->
                atNoDay
                    |> Page.encodeModel
                    |> Decode.decodeValue Page.modelDecoder
                    |> Result.map (PageView.view >> Query.fromHtml >> Query.has [ text "There is no such day to show" ])
                    |> Result.withDefault (Expect.fail "expected the saved page to be read")
        ]



-- THE BOX OVER THE CHARTS


type alias Line =
    { name : String
    , unit : String
    , have : Int
    , compared : Maybe Compared
    }


type alias Compared =
    { typical : Float
    , was : Float
    , change : Maybe Float
    , mark : String
    , kinds : List ( ( String, Bool ), ( Float, Float ) )
    }


lineOf : String -> String -> Compared -> Line
lineOf name unit compared =
    { name = name, unit = unit, have = 120, compared = Just compared }


compared_ : Float -> Float -> Maybe Float -> String -> Compared
compared_ was typical change mark =
    { typical = typical, was = was, change = change, mark = mark, kinds = [] }


encodeLine : Line -> Encode.Value
encodeLine one =
    let
        kind : ( ( String, Bool ), ( Float, Float ) ) -> Encode.Value
        kind ( ( name, worse ), ( was, typical ) ) =
            Encode.object [ ( "name", Encode.string name ), ( "was", Encode.float was ), ( "typical", Encode.float typical ), ( "worse", Encode.bool worse ) ]

        comparison : Compared -> Encode.Value
        comparison c =
            Encode.object
                ([ ( "typical", Encode.float c.typical ), ( "was", Encode.float c.was ), ( "mark", Encode.string c.mark ), ( "kinds", Encode.list kind c.kinds ) ]
                    ++ (c.change |> Maybe.map (\change -> [ ( "change", Encode.float change ) ]) |> Maybe.withDefault [])
                )
    in
    Encode.object
        ([ ( "name", Encode.string one.name ), ( "unit", Encode.string one.unit ), ( "have", Encode.int one.have ) ]
            ++ (one.compared |> Maybe.map (\c -> [ ( "compared", comparison c ) ]) |> Maybe.withDefault [])
        )


{-| The page on Trends with a verdict of the heading, so many stories and the
lines.
-}
judged : String -> Int -> List Line -> Page.Model
judged heading count lines =
    let
        ( last, before ) =
            if count < 30 then
                ( 0, 0 )

            else
                ( min 30 (count // 4), 3 * min 30 (count // 4) )
    in
    showing
        (replyWith
            [ ( "verdict"
              , Encode.object
                    [ ( "heading", Encode.string heading )
                    , ( "stories", Encode.int count )
                    , ( "needed", Encode.int 30 )
                    , ( "full", Encode.int 120 )
                    , ( "last", Encode.int last )
                    , ( "before", Encode.int before )
                    , ( "lines", Encode.list encodeLine lines )
                    ]
              )
            ]
            { days = [ "2026-03-02" ], metrics = [ ( "Working time", "minutes", [ One 43 ] ) ], stories = [ Story "al-1" "2026-03-02" "12:00" [ Just 43 ] ] }
        )


box : Page.Model -> Query.Single Page.Msg
box model =
    section model |> Query.find [ dataPart "verdict" ]


{-| The cells of the box's line of each metric.
-}
cells : List (List String) -> Query.Single Page.Msg -> Expectation
cells rows query =
    query
        |> Query.findAll [ tag "tr" ]
        |> Expect.all
            (Query.count (Expect.equal (List.length rows))
                :: List.indexedMap
                    (\i texts ->
                        Query.index i
                            >> Query.findAll [ tag "td" ]
                            >> Expect.all
                                (Query.count (Expect.equal (List.length texts))
                                    :: List.indexedMap (\j shown -> Query.index j >> Query.has [ exactText shown ]) texts
                                )
                    )
                    rows
            )


working : Line
working =
    lineOf "Working time" "minutes" (compared_ 40 40 (Just 0) "")


agents : Line
agents =
    lineOf "Agents' tokens" "tokens" (compared_ 8000000 13000000 (Just 62.5) "worse")


verdicts : Test
verdicts =
    describe "the box over the charts"
        [ test "has the heading" <|
            \_ ->
                box (judged "Got worse" 120 [ agents ])
                    |> Query.find [ tag "h2" ]
                    |> Query.has [ exactText "Got worse" ]
        , test "has a line for each metric with the typical story, the one before, the change and the mark" <|
            \_ ->
                box
                    (judged "Got worse"
                        120
                        [ working
                        , agents
                        , lineOf "Main session's tokens" "tokens" (compared_ 6000000 3000000 (Just -50) "better")
                        , lineOf "Delivery time" "minutes" (compared_ 60 600 (Just 900) "not judged")
                        ]
                    )
                    |> cells
                        [ [ "Working time", "40 min", "was 40 min", "+0%", "" ]
                        , [ "Agents' tokens", "13.0M", "was 8.0M", "+63%", "worse" ]
                        , [ "Main session's tokens", "3.0M", "was 6.0M", "-50%", "better" ]
                        , [ "Delivery time", "10 h", "was 60 min", "+900%", "not judged" ]
                        ]
        , test "a change that rounds to nothing is written as a rise of 0" <|
            \_ ->
                box (judged "All systems nominal" 120 [ lineOf "Working time" "minutes" (compared_ 500 499 (Just -0.2) "") ])
                    |> cells [ [ "Working time", "499 min", "was 500 min", "+0%", "" ] ]
        , test "with a median before of 0 a line has no percent" <|
            \_ ->
                box (judged "All systems nominal" 120 [ lineOf "Working time" "minutes" (compared_ 0 40 Nothing "not judged") ])
                    |> cells [ [ "Working time", "40 min", "was 0 min", "", "not judged" ] ]
        , test "a metric too few stories have says how many do" <|
            \_ ->
                box (judged "All systems nominal" 120 [ { name = "Main session's tokens", unit = "tokens", have = 2, compared = Nothing } ])
                    |> cells [ [ "Main session's tokens", "too early to tell, 2 of 30 stories have it" ] ]
        , test "a metric not all of 120 stories have says how many do beside its change, when the project has 120" <|
            \_ ->
                box (judged "All systems nominal" 120 [ { working | have = 116 } ])
                    |> cells [ [ "Working time", "40 min", "was 40 min", "+0% 116 of 120", "" ] ]
        , test "a project with fewer than 120 has no such note" <|
            \_ ->
                box (judged "All systems nominal" 119 [ { working | have = 116 } ])
                    |> cells [ [ "Working time", "40 min", "was 40 min", "+0%", "" ] ]
        , test "says how many stories are compared with how many before" <|
            \_ ->
                box (judged "All systems nominal" 97 [ working ])
                    |> Query.has [ exactText "The last 24 stories against the 72 before." ]
        , test "has the tokens by kind of each metric of tokens, and once what a token costs" <|
            \_ ->
                box
                    (judged "All systems nominal"
                        120
                        [ working
                        , lineOf "Agents' tokens"
                            "tokens"
                            { typical = 13000000
                            , was = 8000000
                            , change = Just 62.5
                            , mark = "worse"
                            , kinds =
                                [ ( ( "new input", False ), ( 1000, 1000 ) )
                                , ( ( "written to the cache", False ), ( 1000000, 1000000 ) )
                                , ( ( "read from it", True ), ( 6900000, 11900000 ) )
                                , ( ( "output", False ), ( 100000, 900 ) )
                                ]
                            }
                        , lineOf "Main session's tokens" "tokens" { typical = 1, was = 1, change = Just 0, mark = "", kinds = [ ( ( "output", False ), ( 40000, 40000 ) ) ] }
                        ]
                    )
                    |> Expect.all
                        [ Query.findAll [ dataPart "kinds" ]
                            >> Expect.all
                                [ Query.count (Expect.equal 2)
                                , Query.index 0 >> Query.has [ exactText "Agents' tokens by kind: new input 1k to 1k, written to the cache 1.0M to 1.0M, read from it 6.9M to 11.9M (worse), output 100k to 900." ]
                                , Query.index 1 >> Query.has [ exactText "Main session's tokens by kind: output 40k to 40k." ]
                                ]
                        , only "ratios" [ exactText "Each token sent is counted once: new, written to the cache, or read from it. Against a new one, a token written costs 1.25 to 2 times as much, one read a tenth or less, and one of output 5 times." ]
                        ]
        , test "without tokens by kind it says nothing of what a token costs" <|
            \_ ->
                box (judged "All systems nominal" 120 [ working ])
                    |> none "ratios"
        , test "warns of few stories under 120" <|
            \_ ->
                box (judged "All systems nominal" 119 [ working ])
                    |> only "few" [ containing [ exactText "Few stories: 119 of 120." ], containing [ text "With this few, the heading can be wrong by chance." ] ]
        , test "has no warning at 120" <|
            \_ ->
                box (judged "All systems nominal" 120 [ working ])
                    |> none "few"
        , test "with too few to compare says how many there are, and the charts are shown" <|
            \_ ->
                judged "Too early to tell" 29 [ { name = "Working time", unit = "minutes", have = 29, compared = Nothing } ]
                    |> Expect.all
                        [ box >> Query.has [ exactText "29 of the 30 stories it takes to compare." ]
                        , box >> Query.hasNot [ text "The last" ]
                        , box >> none "few"
                        , section >> Query.findAll [ dataPart "metric" ] >> Query.count (Expect.equal 1)
                        ]
        , test "with no story there is no box" <|
            \_ ->
                showing (withoutStories "gone")
                    |> section
                    |> none "verdict"
        ]
