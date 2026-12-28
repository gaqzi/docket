module Page.Tidy exposing (tidy)

{-| What the components of the page must do for each other after any message.
-}

import Backlog.BacklogSection as BacklogSection
import Dict
import Kit.HeldShift as HeldShift
import Page.Page as Page exposing (Model, removingContext, shownThreads, threadsContext, workContext)
import Reports.Reporter as Reporter
import Sessions.LastMessages as LastMessages
import Sessions.Removing as Removing
import Sessions.Rename as Rename
import Sessions.StartForm exposing (withForm)
import State.Changes.ShownSnapshot exposing (markCards)
import State.Changes.Start as Start
import Threads.ShownThreads exposing (hasStack)
import Threads.Threads as Threads
import Work.WorkSection as WorkSection


{-| Brings the components up to each other, given the page before the message
and the page the message acted on. The order is part of the behaviour. The
threads follow the marks, whether a stack is gone is read off the threads once
settled, and the Work section keeps its lines in place while a rename box is
open on it, so a gone box closes before the section settles.
-}
tidy : { before : Model, acted : Model } -> Model -> Model
tidy { before, acted } carried =
    let
        next : Model
        next =
            followTicks carried

        unmarked : Model
        unmarked =
            { next | heldShift = HeldShift.unmarkChangedBoxes (boxText acted) (boxText next) acted.heldShift next.heldShift }
    in
    foldGoneFirstPrompts (dropGoneQuestion (Page.settleWorkTab (closeRenameBoxIfGone (settleThreads before (markCards unmarked)))))


{-| Puts the ticks in the order the backlog shows them, drops those it no longer
lists, and gives a start form on beads the ones left.
-}
followTicks : Model -> Model
followTicks model =
    if List.isEmpty model.backlogSection.ticked && model.start.form.beads == Nothing then
        model

    else
        let
            tab : BacklogSection.State
            tab =
                model.backlogSection

            followed : BacklogSection.State
            followed =
                { tab | ticked = BacklogSection.stillListed (BacklogSection.drawnProjects model.priorities tab) tab.ticked }
        in
        { model | backlogSection = followed, start = withForm (Start.follow (BacklogSection.selectionOf followed) model.start.form) model.start }


{-| The text of this box; nothing for one never typed in or closed.
-}
boxText : Model -> String -> Maybe String
boxText model box =
    if box == Reporter.reportBoxKey then
        Maybe.map .text model.reporter.reporter

    else if box == Rename.renameBoxKey then
        Maybe.map .text model.renameBox

    else
        case WorkSection.messageBoxOf box model.workSection of
            Just open ->
                Just open.text

            Nothing ->
                Dict.get box model.threads.typed


{-| Brings the threads up to what the page now shows, given the page before the
message.
-}
settleThreads : Model -> Model -> Model
settleThreads before =
    Page.withThreads (Threads.settle ( threadsContext before, before.threads ))


{-| Closes the rename box whose stack or Work line the page no longer shows.
-}
closeRenameBoxIfGone : Model -> Model
closeRenameBoxIfGone model =
    let
        hasLine : Rename.RenameBox -> Bool
        hasLine box =
            WorkSection.workTree (workContext model) model.workSection
                |> List.any (\p -> p.name == box.project && List.any (\n -> n.id == box.session) p.sessions)
    in
    { model | renameBox = Rename.closeGoneRenameBox (hasStack (shownThreads model)) hasLine model.renameBox }


{-| Drops the question about removing a session once what it was asked under is
gone.
-}
dropGoneQuestion : Model -> Model
dropGoneQuestion model =
    { model | removing = Removing.dropStaleQuestion (hasStack (shownThreads model)) (removingContext model) model.removing }


{-| Folds the first prompt of a session the page draws no stack for.
-}
foldGoneFirstPrompts : Model -> Model
foldGoneFirstPrompts model =
    { model | openMessages = LastMessages.forgetFirstPrompts (hasStack (shownThreads model)) model.openMessages }
