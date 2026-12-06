// Logical inputs from Microsoft Quantum's cryptanalysis resource estimates,
// based on Häner et al., arXiv:2001.09580, Table 1 (minimum-width circuit).
// This operation accounts for published resource counts; it does not process keys.
import Std.ResourceEstimation.*;

operation ECCEstimate(bits : Int) : Unit {
    if bits == 256 {
        use qs = Qubit[2124];
        AccountForEstimates([TCount(7387343750), MeasurementCount(118111601)], PSSPCLayout(), qs);
    } elif bits == 384 {
        use qs = Qubit[3151];
        AccountForEstimates([TCount(25941602468), MeasurementCount(660351222)], PSSPCLayout(), qs);
    } else {
        fail "Unsupported curve size";
    }
}
