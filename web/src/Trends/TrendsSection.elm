module Trends.TrendsSection exposing (Context, Dot, Held, Msg(..), State, amount, atAddress, decoder, encode, initial, open, reportStep, update, viewTrends)

{-| The Trends section: the stories of one project, a chart for each metric
docket replies with. It works out nothing of them but where to draw.
-}

import Connection.Effect exposing (Effect(..))
import Connection.Requests as Requests
import Dict exposing (Dict)
import Html exposing (Html, div, h3, option, p, select, text)
import Html.Attributes exposing (attribute, disabled, selected, style, value)
import Html.Events exposing (onBlur, onClick, onFocus, onInput, onMouseEnter, onMouseLeave, preventDefaultOn)
import Json.Decode as Decode exposing (Decoder)
import Json.Encode as Encode
import Kit.Ports as Ports
import Kit.ReportStep as ReportStep
import State.Snapshot.Trends as Trends exposing (Metric, Story, Trends)
import VirtualDom


{-| held is the reply shown, with its body as it came, for a report to keep.
project is the one the reads name, and opening counts how often the section has
been opened, so that a reply to a read of an earlier opening is not taken.
-}
type alias State =
    { held : Maybe Held
    , project : Maybe String
    , opening : Int
    , pointed : Maybe Dot
    , tapped : Maybe Dot -- shown by a tap on a touch screen, so that the next one opens its bead
    }


type alias Held =
    { body : String
    , trends : Trends
    }


{-| A story's dot, by the metric of its chart and the story's id.
-}
type alias Dot =
    { metric : String
    , story : String
    }


type Msg
    = TrendsTick
    | TrendsLoaded Int (Result String ( String, Trends )) -- the opening whose read it answers
    | DotPointed Dot
    | DotLeft
    | DotTapped Dot


{-| What the section reads and does not own.
-}
type alias Context =
    { page : String
    , restoring : Bool -- a page restoring a report reads nothing
    , shown : Bool
    }


initial : State
initial =
    { held = Nothing, project = Nothing, opening = 0, pointed = Nothing, tapped = Nothing }


{-| The section as a page starts it, at the project its address names, if it
names one.
-}
atAddress : Maybe String -> State
atAddress project =
    { initial | project = project }


{-| Opens the section at the project, or at none for docket to choose: what it
shows stays until the reply to that read has come.
-}
open : String -> Maybe String -> State -> ( State, List (Effect Msg) )
open page project state =
    let
        opened : State
        opened =
            { state | project = project, opening = state.opening + 1, pointed = Nothing, tapped = Nothing }
    in
    ( opened, [ read page opened ] )


read : String -> State -> Effect Msg
read page state =
    Ask (Requests.trendsRequest page state.project)
        (Requests.trendsResult Trends.decoder >> TrendsLoaded state.opening)


update : Context -> Msg -> State -> ( State, List (Effect Msg) )
update context msg state =
    case msg of
        TrendsTick ->
            ( state
            , if context.shown && not context.restoring then
                [ read context.page state ]

              else
                []
            )

        TrendsLoaded opening (Ok ( body, trends )) ->
            if opening == state.opening then
                ( { state | held = Just { body = body, trends = trends }, project = named trends }
                , [ Do (Ports.screenRead "trends") ]
                )

            else
                ( state, [] )

        TrendsLoaded _ (Err _) ->
            -- What is shown stays, and the next tick reads again.
            ( state, [] )

        DotPointed dot ->
            ( { state | pointed = Just dot }, [] )

        DotLeft ->
            ( { state | pointed = Nothing, tapped = Nothing }, [] )

        DotTapped dot ->
            ( { state | pointed = Just dot, tapped = Just dot }, [] )


named : Trends -> Maybe String
named trends =
    if trends.project == "" then
        Nothing

    else
        Just trends.project


{-| How a report lists the message. A tick is left out, and so are a failed
read and one that brings what is held.
-}
reportStep : Msg -> State -> ReportStep.Step
reportStep msg state =
    case msg of
        TrendsTick ->
            ReportStep.Unlisted "TrendsTick"

        TrendsLoaded _ (Ok ( body, _ )) ->
            if Maybe.map .body state.held == Just body then
                ReportStep.Unlisted "TrendsLoaded"

            else
                ReportStep.Listed "TrendsLoaded"

        TrendsLoaded _ (Err _) ->
            ReportStep.Unlisted "TrendsLoaded"

        DotPointed _ ->
            ReportStep.Listed "DotPointed"

        DotLeft ->
            ReportStep.Listed "DotLeft"

        DotTapped _ ->
            ReportStep.Listed "DotTapped"


{-| The reply held, for a report; nothing before one has come.
-}
encode : State -> List ( String, Encode.Value )
encode state =
    case state.held of
        Just held ->
            [ ( "trends", Encode.string held.body ) ]

        Nothing ->
            []


{-| Reads back what encode wrote among the fields of a saved page.
-}
decoder : Decoder State
decoder =
    Decode.maybe (Decode.field "trends" Decode.string)
        |> Decode.map
            (\kept ->
                { initial
                    | held =
                        kept
                            |> Maybe.andThen
                                (\body ->
                                    Decode.decodeString Trends.decoder body
                                        |> Result.toMaybe
                                        |> Maybe.map (Held body)
                                )
                }
            )


{-| A number as the section writes it: minutes in whole minutes, from 600 in
whole hours; tokens in thousands, millions or billions.
-}
amount : String -> Float -> String
amount unit value =
    if unit == "minutes" then
        if round value >= 600 then
            String.fromInt (round (value / 60)) ++ " h"

        else
            String.fromInt (round value) ++ " min"

    else if value >= 1.0e9 then
        tenths (value / 1.0e9) ++ "B"

    else if value >= 1.0e8 then
        String.fromInt (round (value / 1.0e6)) ++ "M"

    else if value >= 1.0e6 then
        tenths (value / 1.0e6) ++ "M"

    else if value >= 1000 then
        String.fromInt (round (value / 1000)) ++ "k"

    else
        String.fromInt (round value)


{-| The value with one decimal.
-}
tenths : Float -> String
tenths value =
    let
        counted : Int
        counted =
            round (value * 10)
    in
    String.fromInt (counted // 10) ++ "." ++ String.fromInt (modBy 10 counted)


{-| What a story's dot sends: onBead takes its id and the project's folder.
touch is that the screen is a touch screen, where a first tap on a dot only
shows it.
-}
type alias Events msg =
    { toMsg : Msg -> msg
    , onBead : String -> String -> msg
    , touch : Bool
    }


{-| The section as docket's last reply has it; nothing in it before the first.
onPick takes the name of a picked project.
-}
viewTrends : { toMsg : Msg -> msg, onPick : String -> msg, onBead : String -> String -> msg, touch : Bool, state : State } -> Html msg
viewTrends config =
    Html.section [ attribute "data-piece" "trends" ]
        (case config.state.held of
            Just held ->
                viewPicker config.onPick held.trends
                    ++ stories { toMsg = config.toMsg, onBead = config.onBead, touch = config.touch } config.state held.trends

            Nothing ->
                []
        )


{-| The projects to pick from, with the one of what is shown picked, which is
listed, and cannot be picked, when it has no story. Nothing when none has one.
-}
viewPicker : (String -> msg) -> Trends -> List (Html msg)
viewPicker onPick trends =
    if List.isEmpty trends.projects then
        []

    else
        let
            unlisted : List (Html msg)
            unlisted =
                if List.member trends.project trends.projects then
                    []

                else
                    [ option [ disabled True, selected True ] [ text trends.project ] ]

            listed : List (Html msg)
            listed =
                List.map (\name -> option [ selected (name == trends.project) ] [ text name ]) trends.projects
        in
        -- The value puts the picker back after a pick whose read failed; the
        -- options' selected sets it when it is first drawn.
        [ select [ attribute "aria-label" "Project", value trends.project, onInput onPick ] (unlisted ++ listed) ]


stories : Events msg -> State -> Trends -> List (Html msg)
stories events state trends =
    if trends.project == "" then
        [ p [] [ text "No finished stories yet" ] ]

    else if List.isEmpty trends.days then
        [ p [] [ text ("No finished stories of " ++ trends.project ++ " yet") ] ]

    else
        p [ attribute "data-part" "legend" ]
            [ text "A dot is one story. The thick line is the typical one of the day, the box the middle half, the thin line all but the top and bottom tenth." ]
            :: List.indexedMap (viewMetric events state trends) trends.metrics


viewMetric : Events msg -> State -> Trends -> Int -> Metric -> Html msg
viewMetric events state trends index metric =
    let
        points : List Point
        points =
            pointsOf trends index

        scale : List Float
        scale =
            gridLines (shownValues points metric)

        detail : List (Html msg)
        detail =
            points
                |> List.filter (\point -> state.pointed == Just { metric = metric.name, story = point.story.id })
                |> List.map (viewDetail trends scale)
    in
    div [ attribute "data-part" "metric" ]
        [ h3 [] [ text metric.name ]
        , div [ attribute "data-part" "chart" ]
            (svg "svg"
                [ attribute "viewBox" ("0 0 " ++ number chart.width ++ " " ++ number chart.height) ]
                (List.concatMap (viewGridLine metric.unit scale) scale
                    ++ List.concat (List.indexedMap (viewDay trends metric scale) trends.days)
                    ++ List.map (viewDot events state.tapped trends metric scale) points
                )
                :: detail
            )
        ]


{-| A story that has the chart's metric, with its value and the column of its
day.
-}
type alias Point =
    { story : Story
    , value : Float
    , column : Int
    }


pointsOf : Trends -> Int -> List Point
pointsOf trends index =
    let
        columns : Dict String Int
        columns =
            Dict.fromList (List.indexedMap (\column day -> ( day, column )) trends.days)
    in
    List.filterMap
        (\story ->
            Maybe.map2 (Point story)
                (List.head (List.drop index story.values) |> Maybe.andThen identity)
                (Dict.get story.day columns)
        )
        trends.stories


{-| Every value the chart draws.
-}
shownValues : List Point -> Metric -> List Float
shownValues points metric =
    let
        ends : Maybe Trends.Range -> List Float
        ends range =
            range |> Maybe.map (\r -> [ r.from, r.to ]) |> Maybe.withDefault []
    in
    List.map .value points
        ++ List.concatMap (\spread -> spread.typical :: ends spread.middle ++ ends spread.most)
            (List.filterMap identity metric.spreads)


{-| The values the lines of a scale can stand at: 1, 2 and 5 times powers of
ten. A scale starts at 1, so a value under it is drawn on the bottom line.
-}
steps : List Float
steps =
    List.concatMap (\power -> List.map (\times -> times * 10 ^ toFloat power) [ 1, 2, 5 ]) (List.range 0 14)


{-| The lines of the scale of the values: from the one at or below the lowest
above 0 to the one at or above the highest, two at least, and none without a
value.
-}
gridLines : List Float -> List Float
gridLines values =
    if List.isEmpty values then
        []

    else
        let
            positive : List Float
            positive =
                List.filter (\value -> value > 0) values

            lowest : Float
            lowest =
                List.minimum positive |> Maybe.withDefault 1

            highest : Float
            highest =
                List.maximum positive |> Maybe.withDefault 1

            bottom : Float
            bottom =
                List.filter (\line -> line <= lowest) steps |> List.maximum |> Maybe.withDefault 1

            top : Float
            top =
                List.filter (\line -> line >= highest && line > bottom) steps |> List.minimum |> Maybe.withDefault bottom
        in
        List.filter (\line -> line >= bottom && line <= top) steps


{-| The chart's size and the edges of where it draws values, in its own units.
-}
chart : { width : Float, height : Float, left : Float, right : Float, top : Float, bottom : Float }
chart =
    { width = 600, height = 300, left = 58, right = 594, top = 16, bottom = 260 }


{-| How high up the value is drawn, on a logarithmic scale of the lines.
-}
heightOf : List Float -> Float -> Float
heightOf scale value =
    let
        low : Float
        low =
            List.minimum scale |> Maybe.withDefault 1

        high : Float
        high =
            List.maximum scale |> Maybe.withDefault 10
    in
    chart.bottom - (chart.bottom - chart.top) * logBase 10 (max low value / low) / logBase 10 (high / low)


{-| The width of one of the columns of the days.
-}
columnWidth : Trends -> Float
columnWidth trends =
    (chart.right - chart.left) / toFloat (max 1 (List.length trends.days))


columnLeft : Trends -> Int -> Float
columnLeft trends column =
    chart.left + toFloat column * columnWidth trends


{-| Where across its column a story is drawn, by the time of day it closed.
-}
acrossOf : Trends -> Point -> Float
acrossOf trends point =
    let
        minute : Int
        minute =
            case List.filterMap String.toInt (String.split ":" point.story.time) of
                [ hours, minutes ] ->
                    hours * 60 + minutes

                _ ->
                    0
    in
    columnLeft trends point.column + columnWidth trends * (0.1 + 0.8 * toFloat minute / 1440)


viewGridLine : String -> List Float -> Float -> List (Html msg)
viewGridLine unit scale value =
    let
        height : Float
        height =
            heightOf scale value
    in
    [ svg "line"
        [ attribute "class" "grid", across "x1" chart.left, across "x2" chart.right, across "y1" height, across "y2" height ]
        []
    , svg "text"
        [ attribute "class" "tick", attribute "data-part" "tick", across "x" (chart.left - 4), across "y" (height + 4), attribute "text-anchor" "end" ]
        [ text (amount unit value) ]
    ]


{-| A day's column: its date, and the spread of its stories.
-}
viewDay : Trends -> Metric -> List Float -> Int -> String -> List (Html msg)
viewDay trends metric scale column day =
    let
        width : Float
        width =
            columnWidth trends

        middle : Float
        middle =
            columnLeft trends column + width / 2

        ( dayOfMonth, month ) =
            writtenDate day

        dated : String -> Float -> String -> Html msg
        dated part height written =
            svg "text"
                [ attribute "class" "date", attribute "data-part" part, across "x" middle, across "y" height, attribute "text-anchor" "middle" ]
                [ text written ]

        boxed : Trends.Range -> Html msg
        boxed range =
            svg "rect"
                [ attribute "class" "box"
                , attribute "data-part" "box"
                , across "x" (middle - width * 0.35)
                , across "y" (heightOf scale range.to)
                , across "width" (width * 0.7)
                , across "height" (heightOf scale range.from - heightOf scale range.to)
                ]
                []

        wick : Trends.Range -> Html msg
        wick range =
            svg "line"
                [ attribute "class" "wick", attribute "data-part" "wick", across "x1" middle, across "x2" middle, across "y1" (heightOf scale range.from), across "y2" (heightOf scale range.to) ]
                []

        typical : Float -> List (Html msg)
        typical value =
            let
                height : Float
                height =
                    heightOf scale value
            in
            [ svg "line"
                [ attribute "class" "typical", attribute "data-part" "typical", across "x1" (middle - width * 0.35), across "x2" (middle + width * 0.35), across "y1" height, across "y2" height ]
                []
            , svg "text"
                [ attribute "class"
                    (if modBy 2 column == 0 then
                        "value"

                     else
                        "value odd"
                    )
                , attribute "data-part" "value"
                , across "x" middle
                , across "y" (height - 5)
                , attribute "text-anchor" "middle"
                ]
                [ text (amount metric.unit value) ]
            ]

        spread : List (Html msg)
        spread =
            case List.head (List.drop column metric.spreads) |> Maybe.andThen identity of
                Just found ->
                    List.filterMap identity [ Maybe.map wick found.most, Maybe.map boxed found.middle ]
                        ++ typical found.typical

                Nothing ->
                    []
    in
    dated "date" 277 dayOfMonth :: dated "month" 293 (String.left 3 month) :: spread


{-| The day of the month and the month's name of a day as "2026-03-02".
-}
writtenDate : String -> ( String, String )
writtenDate day =
    case List.filterMap String.toInt (String.split "-" day) of
        [ _, month, dayOfMonth ] ->
            ( String.fromInt dayOfMonth
            , List.head (List.drop (month - 1) months) |> Maybe.withDefault ""
            )

        _ ->
            ( day, "" )


months : List String
months =
    [ "January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December" ]


{-| What a dot says of its story: the id, the title, each number it has and when
it closed.
-}
linesOf : Trends -> Story -> List String
linesOf trends story =
    let
        ( dayOfMonth, month ) =
            writtenDate story.day
    in
    [ story.id, story.title ]
        ++ List.filterMap identity
            (List.map2 (\metric -> Maybe.map (\value -> metric.name ++ " " ++ amount metric.unit value))
                trends.metrics
                story.values
            )
        ++ [ dayOfMonth ++ " " ++ month ++ " " ++ story.time ]


viewDot : Events msg -> Maybe Dot -> Trends -> Metric -> List Float -> Point -> Html msg
viewDot events tapped trends metric scale point =
    let
        dot : Dot
        dot =
            { metric = metric.name, story = point.story.id }

        openBead : msg
        openBead =
            events.onBead point.story.id trends.folder

        -- A tap first shows the story, as a touch screen has no hover. The
        -- mouse events made up for a tap are not heard there: a browser that
        -- sees them change the page can drop the tap's click.
        ( press, hover ) =
            if events.touch then
                ( if tapped == Just dot then
                    openBead

                  else
                    events.toMsg (DotTapped dot)
                , []
                )

            else
                ( openBead
                , [ onMouseEnter (events.toMsg (DotPointed dot)), onMouseLeave (events.toMsg DotLeft) ]
                )
    in
    svg "circle"
        ([ attribute "class" "dot"
         , attribute "data-part" "dot"
         , across "cx" (acrossOf trends point)
         , across "cy" (heightOf scale point.value)
         , attribute "r" "4"
         , attribute "tabindex" "0"
         , attribute "role" "button"
         , attribute "aria-label" (String.join ", " (linesOf trends point.story))
         , onFocus (events.toMsg (DotPointed dot))
         , onBlur (events.toMsg DotLeft)
         , onClick press
         , preventDefaultOn "keydown"
            (Decode.field "key" Decode.string
                |> Decode.andThen
                    (\key ->
                        if key == "Enter" || key == " " then
                            Decode.succeed ( openBead, True )

                        else
                            Decode.fail "the key presses nothing"
                    )
            )
         ]
            ++ hover
        )
        []


{-| The box by a dot that says what it is, on the side of the dot with more
room.
-}
viewDetail : Trends -> List Float -> Point -> Html msg
viewDetail trends scale point =
    let
        x : Float
        x =
            acrossOf trends point

        percent : Float -> String
        percent share =
            number (share * 100) ++ "%"

        side : Html.Attribute msg
        side =
            if x > chart.width / 2 then
                style "right" (percent (1 - x / chart.width))

            else
                style "left" (percent (x / chart.width))
    in
    div
        [ attribute "data-part" "detail", side, style "top" (percent (heightOf scale point.value / chart.height)) ]
        (List.map (\line -> div [] [ text line ]) (linesOf trends point.story))


svg : String -> List (Html.Attribute msg) -> List (Html msg) -> Html msg
svg =
    VirtualDom.nodeNS "http://www.w3.org/2000/svg"


{-| An attribute that is a length or a place, to one decimal.
-}
across : String -> Float -> Html.Attribute msg
across name value =
    attribute name (number value)


number : Float -> String
number value =
    String.fromFloat (toFloat (round (value * 10)) / 10)
