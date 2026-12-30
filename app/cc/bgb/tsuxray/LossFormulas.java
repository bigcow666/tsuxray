package cc.bgb.tsuxray;

import java.util.Locale;

/**
 * Official yamabiko GUI loss display only (3867).
 * Line figures (gui/lib/main.dart): Lost inbound is
 * stats loss_pct with two decimals; Repaired is the
 * recovered count with unit "of delivered" -- counts,
 * never converted to a percentage. Track figures
 * (gui/lib/rail.dart): loss / loss_in are 0..1, absent
 * until measured, shown one decimal as
 * "lost up/down %". No dl ledger, residual, cumulative
 * total, window, or derived account anywhere here.
 * Absent official fields are honest no-data ("--" /
 * official track dash), never a derived number.
 */
final class LossFormulas {
    private LossFormulas() {}

    static String lostInboundText(boolean hasLossPct, double lossPct) {
        if (!hasLossPct || !Double.isFinite(lossPct)) return "--";
        return String.format(Locale.US, "%.2f%%", lossPct);
    }

    /** Official counts on one line for the homepage
     *  cell: "recovered/delivered", never a percentage. */
    static String repairedText(boolean hasRecovered, long recovered,
            boolean hasDelivered, long delivered) {
        if (!hasRecovered || !hasDelivered) return "--";
        return recovered + "/" + delivered;
    }

    /** Official loss / loss_in, always both arrows in
     *  fixed-width columns so rows never shift when a
     *  value appears/disappears (absent until measured
     *  after path reset/new flow): absent renders the
     *  aligned placeholder "--.-", never a stale value
     *  and never a collapsed single figure. Present
     *  zero renders " 0.0". One decimal, direct. */
    static String pathLossText(boolean hasLoss, double loss,
            boolean hasLossIn, double lossIn) {
        return "丢包 ↑" + trackPct(hasLoss, loss)
                + " ↓" + trackPct(hasLossIn, lossIn) + " %";
    }

    private static String trackPct(boolean has, double v) {
        if (!has || !Double.isFinite(v)) return "--.-";
        return String.format(Locale.US, "%4.1f", v * 100.0);
    }
}
