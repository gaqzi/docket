module Tidy exposing (tidy)

{-| What the parts of the page must do for each other after any message.
-}

import BacklogTab
import Dict
import DrawnBoard exposing (markCards)
import HeldShift
import LastMessages
import Page exposing (Model, removingContext, shownThreads, threadsContext, workContext)
import Removing
import Rename
import Reporter
import ShownThreads exposing (hasStack)
import Start
import StartForm exposing (withForm)
import Threads
import WorkTab


{-| Brings the parts up to each other, given the page before the message and the
page the message acted on. The order is part of the behaviour. The threads
follow the marks, whether a stack is gone is read off the threads once settled,
and the Work tab keeps its lines in place while a rename box is open on it, so a
gone box closes before the tab settles.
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
    if List.isEmpty model.backlogTab.ticked && model.start.form.beads == Nothing then
        model

    else
        let
            tab : BacklogTab.State
            tab =
                model.backlogTab

            followed : BacklogTab.State
            followed =
                { tab | ticked = BacklogTab.stillListed (BacklogTab.drawnProjects model.priorities tab) tab.ticked }
        in
        { model | backlogTab = followed, start = withForm (Start.follow (BacklogTab.selectionOf followed) model.start.form) model.start }


{-| The text of this box; nothing for one never typed in or closed.
-}
boxText : Model -> String -> Maybe String
boxText model box =
    if box == Reporter.reportBoxKey then
        Maybe.map .text model.reporter.reporter

    else if box == Rename.renameBoxKey then
        Maybe.map .text model.renameBox

    else
        case WorkTab.messageBoxOf box model.workTab of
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
            WorkTab.workTree (workContext model) model.workTab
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
