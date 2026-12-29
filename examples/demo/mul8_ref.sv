// Reference model for mul8: the obvious version. Reviewers check this, not
// the shift-and-add RTL.
module mul8_ref (
  input  logic [7:0]  a,
  input  logic [7:0]  b,
  output logic [15:0] p
);
  assign p = a * b;
endmodule
