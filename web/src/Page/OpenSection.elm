module Page.OpenSection exposing (openSection, openTrends, openWorkAt)

{-| What opening a section does to the other components of the page.
-}

import Backlog.BacklogSection as BacklogSection
import Connection.Effect as Effect exposing (Effect(..), moveTo)
import Connection.Requests as Requests
import Kit.Ports as Ports
import Kit.Scroll as Scroll exposing (Motion(..))
import Page.BeadTitles as BeadTitles
import Page.Page exposing (Model, Msg(..))
import State.Changes.ShownSnapshot exposing (workLineId)
import Threads.Threads as Threads
import Trends.TrendsSection as TrendsSection
import Work.WorkSection as WorkSection


{-| Shows a section's screen, which ends any typing; opening the screen already
shown changes nothing in the model. The shell hears of both, as a report's
address is not its screen's. With fromTop the screen is shown from its top and
not where it was left.
-}
openSection : { screen : String, fromTop : Bool } -> Model -> ( Model, List (Effect Msg) )
openSection { screen, fromTop } =
    open { screen = screen, fromTop = fromTop, project = Nothing }


{-| Opens Trends at the project an address or a pick names, or at its plain
address.
-}
openTrends : Maybe String -> Model -> ( Model, List (Effect Msg) )
openTrends project =
    open { screen = "trends", fromTop = False, project = project }


{-| project is the one Trends is opened at.
-}
open : { screen : String, fromTop : Bool, project : Maybe String } -> Model -> ( Model, List (Effect Msg) )
open { screen, fromTop, project } model =
    let
        query : String
        query =
            Requests.trendsQuery project

        shown : Model
        shown =
            if screen == model.screen then
                model

            else
                { model | screen = screen, threads = Threads.leaveTyping model.threads, pressed = Nothing, beadTitles = BeadTitles.endHover model.beadTitles, backlogSection = BacklogSection.closeChoices model.backlogSection }

        ( opened, reads ) =
            case screen of
                "backlog" ->
                    ( shown, [ Effect.map BacklogSectionMsg (BacklogSection.read model.page) ] )

                "trends" ->
                    TrendsSection.open model.page project shown.trendsSection
                        |> Tuple.mapBoth (\trends -> { shown | trendsSection = trends }) (List.map (Effect.map TrendsSectionMsg))

                _ ->
                    ( shown, [] )
    in
    ( opened, Do (Ports.showScreen { from = model.screen, to = screen, fromTop = fromTop, query = query }) :: reads )


{-| Opens the Work section at a session's line.
-}
openWorkAt : String -> String -> Model -> ( Model, List (Effect Msg) )
openWorkAt project session model =
    -- From the top: a line that has gone by the time of the press then
    -- leaves Work at its top, not where it was left.
    openSection { screen = "work", fromTop = True } { model | workSection = WorkSection.unfold project model.workSection }
        |> Tuple.mapSecond (\effects -> effects ++ moveTo (Scroll.Element (workLineId project session)) Jump)
