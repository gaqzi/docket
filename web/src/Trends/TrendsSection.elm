module Trends.TrendsSection exposing (Address, Context, Dot, Held, Msg(..), State, atAddress, decoder, encode, initial, open, plainAddress, reportStep, update, viewTrends)

{-| The Trends section: the stories of one project up to one day, a chart for
each metric docket replies with. It works out nothing of them but where to draw.
-}

import Connection.Effect exposing (Effect(..))
import Connection.Requests as Requests exposing (TrendsFailure(..))
import Dict exposing (Dict)
import Html exposing (Html, button, div, h3, option, p, select, span, text)
import Html.Attributes exposing (attribute, disabled, selected, style, type_, value)
import Html.Events exposing (onBlur, onClick, onFocus, onInput, onMouseEnter, onMouseLeave, preventDefaultOn)
import Json.Decode as Decode exposing (Decoder)
import Json.Encode as Encode
import Kit.Controls exposing (cannotStartSentence)
import Kit.Ports as Ports
import Kit.ReportStep as ReportStep
import Kit.RichView as RichView
import State.Snapshot.Trends as Trends exposing (Day, Metric, Standout, Story, Trends)
import Trends.Amount exposing (amount)
import Trends.BuiltAsOneList exposing (viewBuiltAsOne)
import Trends.Dates exposing (writtenDate, writtenDay)
import Trends.Prompt exposing (prompt, storyPrompt)
import Trends.StandOutList exposing (overTimes, viewStandOut)
import Trends.VerdictBox exposing (viewVerdict)
import VirtualDom


{-| What the page's address names of the section: the project and the day,
each Nothing when it names none. A day is "now" or as "2026-03-02", and none is
yesterday.
-}
type alias Address =
    { project : Maybe String
    , day : Maybe String
    }


plainAddress : Address
plainAddress =
    { project = Nothing, day = Nothing }


{-| held is the reply shown, with its body as it came, for a report to keep,
and noSuchDay that docket has refused the day instead. project and day are the
ones the reads name, and opening counts how often the section has been opened,
so that a reply to a read of an earlier opening is not taken. allListed is
that the owner asked for all the stories that stand out.
-}
type alias State =
    { held : Maybe Held
    , noSuchDay : Bool
    , project : Maybe String
    , day : Maybe String
    , opening : Int
    , pointed : Maybe Dot
    , tapped : Maybe Dot -- shown by a tap on a touch screen, so that the next one opens its bead
    , allListed : Bool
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
    | TrendsLoaded Int (Result TrendsFailure ( String, Trends )) -- the opening whose read it answers
    | DotPointed Dot
    | DotLeft
    | DotTapped Dot
    | DiscussPressed
    | DiscussStoryPressed Standout
    | MorePressed


{-| What the section reads and does not own.
-}
type alias Context =
    { page : String
    , restoring : Bool -- a page restoring a report reads nothing
    , shown : Bool
    }


initial : State
initial =
    { held = Nothing, noSuchDay = False, project = Nothing, day = Nothing, opening = 0, pointed = Nothing, tapped = Nothing, allListed = False }


{-| The section as a page starts it, at what its address names.
-}
atAddress : Address -> State
atAddress address =
    { initial | project = address.project, day = address.day }


{-| Opens the section at the address: what it shows stays until the reply to
that read has come.
-}
open : String -> Address -> State -> ( State, List (Effect Msg) )
open page address state =
    let
        opened : State
        opened =
            { state | noSuchDay = False, project = address.project, day = address.day, opening = state.opening + 1, pointed = Nothing, tapped = Nothing, allListed = False }
    in
    ( opened, [ read page opened ] )


read : String -> State -> Effect Msg
read page state =
    Ask (Requests.trendsRequest page state)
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

        TrendsLoaded opening result ->
            if opening == state.opening then
                loaded result state

            else
                ( state, [] )

        DotPointed dot ->
            ( { state | pointed = Just dot }, [] )

        DotLeft ->
            ( { state | pointed = Nothing, tapped = Nothing }, [] )

        DotTapped dot ->
            ( { state | pointed = Just dot, tapped = Just dot }, [] )

        DiscussPressed ->
            ( state, Maybe.withDefault [] (Maybe.map List.singleton (Maybe.andThen discussing state.held)) )

        DiscussStoryPressed story ->
            ( state, Maybe.withDefault [] (Maybe.map List.singleton (Maybe.andThen (discussingOne story) state.held)) )

        MorePressed ->
            ( { state | allListed = True }, [] )


{-| The start form asked for, on what is shown.
-}
discussing : Held -> Maybe (Effect Msg)
discussing held =
    Maybe.map2 (\project first -> StartWith { project = project, prompt = first })
        held.trends.startAs
        (prompt held.trends)


{-| The start form asked for, on one story that stands out.
-}
discussingOne : Standout -> Held -> Maybe (Effect Msg)
discussingOne story held =
    Maybe.map2 (\project first -> StartWith { project = project, prompt = first })
        held.trends.startAs
        (storyPrompt held.trends story)


loaded : Result TrendsFailure ( String, Trends ) -> State -> ( State, List (Effect Msg) )
loaded result state =
    case result of
        Ok ( body, trends ) ->
            ( { state | held = Just { body = body, trends = trends }, noSuchDay = False, project = named trends }
            , [ Do (Ports.screenRead "trends") ]
            )

        Err NoSuchDay ->
            ( { state | held = Nothing, noSuchDay = True }, [ Do (Ports.screenRead "trends") ] )

        Err NoTrends ->
            -- What is shown stays, and the next tick reads again.
            ( state, [] )


named : Trends -> Maybe String
named trends =
    if trends.project == "" then
        Nothing

    else
        Just trends.project


{-| How a report lists the message. A tick is left out, and so are a failed
read and one that brings what is shown.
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

        TrendsLoaded _ (Err NoSuchDay) ->
            if state.noSuchDay then
                ReportStep.Unlisted "TrendsLoaded"

            else
                ReportStep.Listed "TrendsLoaded"

        TrendsLoaded _ (Err NoTrends) ->
            ReportStep.Unlisted "TrendsLoaded"

        DotPointed _ ->
            ReportStep.Listed "DotPointed"

        DotLeft ->
            ReportStep.Listed "DotLeft"

        DotTapped _ ->
            ReportStep.Listed "DotTapped"

        DiscussPressed ->
            ReportStep.Listed "DiscussPressed"

        DiscussStoryPressed _ ->
            ReportStep.Listed "DiscussStoryPressed"

        MorePressed ->
            ReportStep.Listed "MorePressed"


{-| What is shown, for a report; nothing before a reply has come.
-}
encode : State -> List ( String, Encode.Value )
encode state =
    (case state.held of
        Just held ->
            [ ( "trends", Encode.string held.body ) ]

        Nothing ->
            []
    )
        ++ (if state.noSuchDay then
                [ ( "trendsNoSuchDay", Encode.bool True ) ]

            else
                []
           )
        ++ (if state.allListed then
                [ ( "trendsAllListed", Encode.bool True ) ]

            else
                []
           )


{-| Reads back what encode wrote among the fields of a saved page.
-}
decoder : Decoder State
decoder =
    Decode.map3
        (\kept refused all ->
            { initial
                | held =
                    kept
                        |> Maybe.andThen
                            (\body ->
                                Decode.decodeString Trends.decoder body
                                    |> Result.toMaybe
                                    |> Maybe.map (Held body)
                            )
                , noSuchDay = refused /= Nothing
                , allListed = all /= Nothing
            }
        )
        (Decode.maybe (Decode.field "trends" Decode.string))
        (Decode.maybe (Decode.field "trendsNoSuchDay" Decode.bool))
        (Decode.maybe (Decode.field "trendsAllListed" Decode.bool))


{-| What the section's dots and list send: onBead and onBeadHover take a
story's id and the project's folder. touch is that the screen is a touch
screen, where a first tap on a dot only shows it.
-}
type alias Events msg =
    { toMsg : Msg -> msg
    , onBead : String -> String -> msg
    , onBeadHover : String -> String -> RichView.Anchor -> msg
    , onBeadLeave : msg
    , touch : Bool
    }


{-| The section as docket's last reply has it; nothing in it before the first.
onAddress takes the address a pick or a button asks for.
-}
viewTrends :
    { toMsg : Msg -> msg
    , onAddress : Address -> msg
    , onBead : String -> String -> msg
    , onBeadHover : String -> String -> RichView.Anchor -> msg
    , onBeadLeave : msg
    , touch : Bool
    , state : State
    }
    -> Html msg
viewTrends config =
    Html.section [ attribute "data-piece" "trends" ]
        (if config.state.noSuchDay then
            viewNoSuchDay config.onAddress config.state.project

         else
            case config.state.held of
                Just held ->
                    viewHead config.onAddress config.state held.trends
                        ++ viewMissing held.trends
                        ++ viewOthersWorse config.onAddress config.state held.trends
                        ++ stories { toMsg = config.toMsg, onBead = config.onBead, onBeadHover = config.onBeadHover, onBeadLeave = config.onBeadLeave, touch = config.touch } config.state held.trends

                Nothing ->
                    []
        )


viewNoSuchDay : (Address -> msg) -> Maybe String -> List (Html msg)
viewNoSuchDay onAddress project =
    let
        offered : String -> Maybe String -> Html msg
        offered name day =
            button [ type_ "button", attribute "aria-label" name, onClick (onAddress { project = project, day = day }) ] [ text name ]
    in
    [ p [] [ text "There is no such day to show" ]
    , div [ attribute "data-part" "head" ] [ offered "Yesterday" Nothing, offered "Now" (Just "now") ]
    ]


{-| The row over the section: the projects to pick from, the day shown and the
buttons to others. Nothing when no project has a story.
-}
viewHead : (Address -> msg) -> State -> Trends -> List (Html msg)
viewHead onAddress state trends =
    if List.isEmpty trends.projects then
        []

    else
        [ div [ attribute "data-part" "head" ]
            (viewPicker (\name -> onAddress { project = Just name, day = state.day }) trends
                :: (Maybe.withDefault [] <|
                        Maybe.map (viewDays (\day -> onAddress { project = shownProject state trends, day = day })) trends.day
                   )
            )
        ]


{-| The project of what is shown, which the buttons keep.
-}
shownProject : State -> Trends -> Maybe String
shownProject state trends =
    case named trends of
        Just name ->
            Just name

        Nothing ->
            state.project


{-| The projects, with the one of what is shown picked, which is listed, and
cannot be picked, when it has no story.
-}
viewPicker : (String -> msg) -> Trends -> Html msg
viewPicker onPick trends =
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
    select [ attribute "aria-label" "Project", value trends.project, onInput onPick ] (unlisted ++ listed)


{-| The day shown between the buttons for the days before and after it, and the
button for today. onDay takes the day a button asks for.
-}
viewDays : (Maybe String -> msg) -> Day -> List (Html msg)
viewDays onDay day =
    let
        to : String -> String -> Maybe String -> Html msg
        to name written asked =
            button
                (type_ "button"
                    :: attribute "aria-label" name
                    :: (case asked of
                            Just found ->
                                [ onClick
                                    (onDay
                                        (if found == "" then
                                            Nothing

                                         else
                                            Just found
                                        )
                                    )
                                ]

                            Nothing ->
                                [ disabled True ]
                       )
                )
                [ text written ]

        now : Maybe String
        now =
            if day.relative == "today" then
                Nothing

            else
                Just "now"
    in
    [ to "The day before" "←" day.before
    , span [ attribute "data-part" "day" ] [ text (dayName day) ]
    , to "The day after" "→" day.after
    , to "Now" "Now" now
    ]


dayName : Day -> String
dayName day =
    case day.relative of
        "today" ->
            "Today so far, " ++ writtenDay day.date

        "yesterday" ->
            "Yesterday, " ++ writtenDay day.date

        _ ->
            writtenDay day.date


{-| A line for each other project that got worse, which leads there, on the day
shown.
-}
viewOthersWorse : (Address -> msg) -> State -> Trends -> List (Html msg)
viewOthersWorse onAddress state trends =
    let
        too : String
        too =
            if Maybe.map .heading trends.verdict == Just "Got worse" then
                " too"

            else
                ""

        line : String -> Html msg
        line name =
            button [ type_ "button", attribute "data-part" "other", onClick (onAddress { project = Just name, day = state.day }) ]
                [ text (name ++ " got worse" ++ too) ]
    in
    List.map line trends.othersWorse


viewMissing : Trends -> List (Html msg)
viewMissing trends =
    if Maybe.map .partial trends.day == Just True then
        [ p [ attribute "data-part" "missing" ] [ text "A cost is logged an hour or more after its story closed, so the last hour or two are missing." ] ]

    else
        []


stories : Events msg -> State -> Trends -> List (Html msg)
stories events state trends =
    if List.isEmpty trends.days then
        [ p [] [ text (noStories trends) ] ]

    else
        viewBox events state.allListed trends
            ++ p [ attribute "data-part" "legend" ]
                [ text ("A dot is one story. The thick line is the typical one of the day, the box the middle half, the thin line all but the top and bottom tenth. Orange: " ++ overTimes trends.standOutFactor ++ " the typical story.") ]
            :: List.indexedMap (viewMetric events state trends) trends.metrics
            ++ viewBuiltAsOne (beadId events trends) trends.builtAsOne


{-| What is said with no story to chart: a project with stories on other days
has none by the day shown.
-}
noStories : Trends -> String
noStories trends =
    let
        ofProject : String
        ofProject =
            if trends.project == "" then
                ""

            else
                " of " ++ trends.project
    in
    "No finished stories"
        ++ ofProject
        ++ (case trends.day of
                Just day ->
                    let
                        later : Bool
                        later =
                            if trends.project == "" then
                                not (List.isEmpty trends.projects)

                            else
                                List.member trends.project trends.projects
                    in
                    if later then
                        " by " ++ writtenDay day.date

                    else
                        " yet"

                Nothing ->
                    " yet"
           )


{-| The id of a bead of the project shown, which opens it.
-}
beadId : Events msg -> Trends -> String -> Html msg
beadId events trends id =
    RichView.beadLink
        { onBead = \bead -> events.onBead bead trends.folder
        , onBeadHover = \bead -> events.onBeadHover bead trends.folder
        , onBeadLeave = events.onBeadLeave
        }
        id
        [ text id ]


viewBox : Events msg -> Bool -> Trends -> List (Html msg)
viewBox events allListed trends =
    let
        after : List (Html msg)
        after =
            viewDiscuss events trends ++ viewList events allListed trends
    in
    Maybe.withDefault [] (Maybe.map (viewVerdict (beadId events trends) trends.behind after >> List.singleton) trends.verdict)


{-| The button that asks for a session on what the box says, off with why beside
it when no session can be started on the project.
-}
viewDiscuss : Events msg -> Trends -> List (Html msg)
viewDiscuss events trends =
    let
        pressed : Html.Attribute msg
        pressed =
            if trends.startAs == Nothing then
                disabled True

            else
                onClick (events.toMsg DiscussPressed)

        why : List (Html msg)
        why =
            if trends.startAs == Nothing && trends.workspace /= "" then
                [ span [] [ text (cannotStartSentence (trends.workspace ++ "/")) ] ]

            else
                []
    in
    [ div [ attribute "data-part" "actions" ]
        (button [ type_ "button", attribute "data-part" "discuss", pressed ] [ text "Discuss" ] :: why)
    ]


{-| The stories that stand out, with the ways into a bead and into a session on
one.
-}
viewList : Events msg -> Bool -> Trends -> List (Html msg)
viewList events allListed trends =
    viewStandOut
        { onBead = \id -> events.onBead id trends.folder
        , onBeadHover = \id -> events.onBeadHover id trends.folder
        , onBeadLeave = events.onBeadLeave
        , onDiscuss = Maybe.map (\_ -> DiscussStoryPressed >> events.toMsg) trends.startAs
        , onMore = events.toMsg MorePressed
        }
        trends.standOutFactor
        allListed
        trends.standOut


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


{-| What a dot says of its story: the id, the title, each number it has and when
it closed.
-}
linesOf : Trends -> Story -> List String
linesOf trends story =
    [ story.id, story.title ]
        ++ List.filterMap identity
            (List.map2 (\metric -> Maybe.map (\value -> metric.name ++ " " ++ amount metric.unit value))
                trends.metrics
                story.values
            )
        ++ [ writtenDay story.day ++ " " ++ story.time ]


{-| Whether docket says the story stands out by the metric.
-}
standsOutBy : Metric -> Story -> Trends -> Bool
standsOutBy metric story trends =
    List.any (\out -> out.id == story.id && List.any (\n -> n.name == metric.name && n.over) out.numbers) trends.standOut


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
         , attribute "data-mark"
            (if standsOutBy metric point.story trends then
                "out"

             else
                ""
            )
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
